package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed web/*
var webFiles embed.FS

type person struct {
	Name, ID    string
	Business    bool
	salt, token string
	hash        []byte
}
type message struct {
	ID                         int
	ReplyTo                    int
	From, To, Text, File, Time string
	Filename                   string
}
type session struct {
	id      string
	expires time.Time
}
type pilot struct {
	sync.Mutex
	workspace
	bridge   *bridgeConfig
	receiver string
	hooks    map[string]*hookCheck
	people   map[string]*person
	sessions map[string]session
	messages []message
	files    map[string][]byte
	signals  map[string][]json.RawMessage
	seen     map[string]int
	used     int
}

func newPilot() *pilot {
	return &pilot{hooks: map[string]*hookCheck{}, workspace: workspace{updates: map[string]*update{}, threads: map[string]thread{}, replies: map[string][]string{}, calls: map[string]callEntry{}}, people: map[string]*person{}, sessions: map[string]session{}, files: map[string][]byte{}, signals: map[string][]json.RawMessage{}, seen: map[string]int{}}
}
func runWeb() {
	p := newPilot()
	var bridgeErr error
	p.bridge, bridgeErr = loadBridge()
	if bridgeErr != nil {
		log.Fatal(bridgeErr)
	}
	if p.bridge != nil && os.Getenv("WAPI_EPHEMERAL") == "1" {
		log.Fatal("bridge requires persistent storage")
	}

	if err := p.loadWeb(); err != nil {
		log.Fatal(err)
	}
	if p.db != nil {
		defer p.db.Close()
	}

	stop, err := p.startReceiver()
	if err != nil {
		log.Fatal(err)
	}
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.startBridge(ctx)
	assets, _ := fs.Sub(webFiles, "web")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(assets))
	mux.HandleFunc("GET /mode", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, obj{"saved": p.db != nil}) })
	mux.Handle("/app/", p)
	mux.Handle("/v21.0/", p)
	s := http.Server{Addr: "127.0.0.1:8080", ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:8080" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://127.0.0.1:8080") {
			http.Error(w, "Use http://127.0.0.1:8080", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; media-src 'self' blob:; img-src 'self' blob:")
		mux.ServeHTTP(w, r)
	})}
	log.Print("Wapi test workspace http://127.0.0.1:8080 — test data only")
	log.Fatal(s.ListenAndServe())
}
func (p *pilot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.Lock()
	defer p.Unlock()
	if strings.HasPrefix(r.URL.Path, "/v21.0/") {
		p.api(w, r)
		return
	}
	if r.Header.Get("X-Wapi") != "1" {
		fail(w, 403, "Open Wapi locally")
		return
	}
	cookie, _ := r.Cookie("wapi")
	var key string
	if cookie != nil {
		key = cookie.Value
	}
	sess := p.sessions[key]
	me := p.people[sess.id]
	route := r.Method + " " + r.URL.Path
	if route == "POST /app/signup" || route == "POST /app/login" {
		var a struct {
			Name, Password string
			Business       bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&a) != nil {
			fail(w, 400, "Invalid account")
			return
		}
		a.Name = strings.TrimSpace(a.Name)
		if a.Name == "" || len([]rune(a.Name)) > 40 || len(a.Password) < 8 {
			fail(w, 400, "Enter a name and at least 8 password characters")
			return
		}
		var found *person
		for _, u := range p.people {
			if strings.EqualFold(u.Name, a.Name) {
				found = u
			}
		}
		if route == "POST /app/signup" {
			if found != nil || len(p.people) >= 32 {
				fail(w, 409, "Name taken or test workspace full")
				return
			}
			found = &person{Name: a.Name, ID: strconv.Itoa(10001 + len(p.people)), Business: a.Business, salt: secret(), token: secret()}
			found.hash, _ = pbkdf2.Key(sha256.New, a.Password, []byte(found.salt), 600000, 32)
			if err := p.save("accounts", found.ID, accountRecord{found.Name, found.ID, found.salt, found.Business, found.hash}, nil); err != nil {
				fail(w, 503, "Cannot save account")
				return
			}
			p.people[found.ID] = found
			for id := range p.people {
				p.notify(id)
			}
		} else {
			if found == nil {
				fail(w, 401, "Check name and password")
				return
			}
			h, _ := pbkdf2.Key(sha256.New, a.Password, []byte(found.salt), 600000, 32)
			if !hmac.Equal(h, found.hash) {
				fail(w, 401, "Check name and password")
				return
			}
		}
		delete(p.sessions, key)
		key = secret()
		p.sessions[key] = session{found.ID, time.Now().Add(8 * time.Hour)}
		http.SetCookie(w, &http.Cookie{Name: "wapi", Value: key, Path: "/app", SameSite: http.SameSiteStrictMode, HttpOnly: true})
		reply(w, 200, found)
		return
	}
	if me == nil || time.Now().After(sess.expires) {
		fail(w, 401, "Sign in again")
		return
	}
	id := me.ID
	q := r.URL.Query()
	to := q.Get("to")
	switch route {
	case "POST /app/logout":
		delete(p.sessions, key)
		delete(p.signals, id)
		p.notify(id)
		reply(w, 200, true)
	case "GET /app/settings":
		if !me.Business {
			fail(w, 403, "Business only")
			return
		}
		h := p.hook(id)
		h.mu.Lock()
		reply(w, 200, obj{"PhoneID": id, "BusinessID": "9" + id, "Token": me.token, "Enabled": h.enabled, "Last": h.last})
		h.mu.Unlock()
	case "POST /app/subscribe", "POST /app/unsubscribe":
		if !me.Business {
			fail(w, 403, "Business only")
			return
		}
		if route == "POST /app/unsubscribe" {
			r.Method = "DELETE"
		}
		p.subscription(w, r, id)
	case "POST /app/rotate":
		if !me.Business {
			fail(w, 403, "Business only")
			return
		}
		me.token = secret()
		reply(w, 200, true)
	case "POST /app/thread":
		if p.people[to] == nil || id == to {
			fail(w, 400, "Choose a contact")
			return
		}
		var change struct {
			Read     int
			Blocked  *bool
			Status   *string
			Notes    *string
			FollowUp *string
			Pinned   *bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&change) != nil {
			fail(w, 400, "Invalid conversation update")
			return
		}
		k := id + ":" + to
		t := p.threads[k]
		if change.Read > t.Read {
			if change.Read > len(p.messages) || p.messages[change.Read-1].To != id || p.messages[change.Read-1].From != to {
				fail(w, 400, "Unknown message")
				return
			}
			t.Read = change.Read
		}
		if change.Blocked != nil {
			t.Blocked = *change.Blocked
		}
		if change.Notes != nil || change.FollowUp != nil || change.Pinned != nil {
			if !me.Business {
				fail(w, 403, "Business only")
				return
			}
			if change.Notes != nil {
				if len([]rune(*change.Notes)) > 2000 {
					fail(w, 400, "Note too long")
					return
				}
				t.Notes = *change.Notes
			}
			if change.FollowUp != nil {
				v := strings.TrimSpace(*change.FollowUp)
				if v != "" {
					if _, err := time.Parse(time.RFC3339, v); err != nil {
						fail(w, 400, "Invalid follow-up date")
						return
					}
				}
				t.FollowUp = v
			}
			if change.Pinned != nil {
				t.Pinned = *change.Pinned
			}
		}
		if change.Status != nil {
			if !me.Business {
				fail(w, 403, "Business only")
				return
			}
			switch *change.Status {
			case "open", "follow", "done":
				t.Status = *change.Status
			default:
				fail(w, 400, "Invalid status")
				return
			}
		}
		if err := p.save("threads", k, t, nil); err != nil {
			fail(w, 503, "Cannot save settings")
			return
		}
		p.threads[k] = t
		p.notify(id, to)
		reply(w, 200, t)
	case "POST /app/replies":
		if !me.Business {
			fail(w, 403, "Business only")
			return
		}
		var a []string
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&a) != nil || len(a) > 12 {
			fail(w, 400, "Use up to 12 replies")
			return
		}
		for i, v := range a {
			a[i] = strings.TrimSpace(v)
			if a[i] == "" || len([]rune(v)) > 500 {
				fail(w, 400, "Use 1–500 characters per reply")
				return
			}
		}
		if err := p.save("replies", id, a, nil); err != nil {
			fail(w, 503, "Cannot save replies")
			return
		}
		p.replies[id] = a
		p.notify(id)
		reply(w, 200, true)
	case "GET /app/state":
		version, _ := strconv.Atoi(q.Get("version"))
		u := p.watch(id)
		if version == u.version && len(p.signals[id]) == 0 {
			ch := u.changed
			p.Unlock()
			select {
			case <-ch:
			case <-r.Context().Done():
			case <-time.After(18 * time.Second):
			}
			p.Lock()
			if r.Context().Err() != nil {
				return
			}
			if p.sessions[key].id != id || time.Now().After(sess.expires) {
				fail(w, 401, "Sign in again")
				return
			}
			if version == u.version {
				reply(w, 200, obj{"idle": true})
				return
			}
		}
		threads := map[string]thread{}
		reads := map[string]int{}
		unavailable := map[string]bool{}
		for other := range p.people {
			threads[other] = p.threads[id+":"+other]
			if p.blocked(id, other) {
				unavailable[other] = true
			} else {
				reads[other] = p.threads[other+":"+id].Read
			}
		}

		since, _ := strconv.Atoi(q.Get("since"))
		if since < 0 || since > len(p.messages) {
			since = 0
		}
		list := []message{}
		for _, m := range p.messages[since:] {
			if m.From == id || m.To == id {
				list = append(list, m)
			}
		}
		signals := p.signals[id]
		delete(p.signals, id)
		p.notify(id)
		reply(w, 200, obj{"version": u.version, "threads": threads, "reads": reads, "unavailable": unavailable, "replies": p.replies[id], "me": me, "people": p.people, "messages": list, "signals": signals, "cursor": len(p.messages)})
	case "GET /app/calls":
		reply(w, 200, fmtCalls(p.callList(id, to), id))
	case "GET /app/file":
		i, _ := strconv.Atoi(q.Get("id"))
		if i > 0 && i <= len(p.messages) {
			m := p.messages[i-1]
			if m.File != "" && (m.From == id || m.To == id) {
				name := m.Filename
				if name == "" {
					name = "wapi." + m.File
				}
				w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
				w.Header().Set("Content-Type", "application/octet-stream")
				data := p.file(i)
				if data == nil {
					fail(w, 404, "File unavailable")
					return
				}
				p.Unlock()
				defer p.Lock()
				w.Write(data)
				return
			}
		}
		fail(w, 404, "File unavailable")
	case "POST /app/send", "POST /app/signal":
		if p.people[to] == nil || to == id {
			fail(w, 400, "Choose someone")
			return
		}
		if p.blocked(id, to) {
			fail(w, 403, "Conversation unavailable")
			return
		}
		if route == "POST /app/signal" {
			raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
			if e != nil || !json.Valid(raw) || len(p.signals[to]) >= 25 {
				fail(w, 400, "Call unavailable")
				return
			}
			if !p.handleSignal(w, id, to, raw) {
				return
			}
			sig, _ := json.Marshal(obj{"from": id, "data": json.RawMessage(raw)})
			p.signals[to] = append(p.signals[to], sig)
			p.notify(to)
			reply(w, 200, true)
			return
		}
		replyTo := 0
		if q.Get("reply") != "" {
			var err error
			replyTo, err = strconv.Atoi(q.Get("reply"))
			if err != nil || replyTo < 1 || replyTo > len(p.messages) {
				fail(w, 400, "Invalid reply")
				return
			}
			orig := p.messages[replyTo-1]
			if !((orig.From == id && orig.To == to) || (orig.From == to && orig.To == id)) {
				fail(w, 403, "Invalid reply")
				return
			}
		}
		if len(p.messages) >= 5000 {
			fail(w, 409, "Local workspace message limit reached")
			return
		}
		if q.Has("file") {
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMedia))
			if e != nil || p.used+len(b) > 64<<20 {
				fail(w, 413, "8 MiB per file, 64 MiB per test workspace")
				return
			}
			ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "application/pdf": "pdf", "video/mp4": "mp4", "video/webm": "vidwebm"}[http.DetectContentType(b)]
			filename := q.Get("name")
			if !utf8.ValidString(filename) || len([]rune(filename)) > 120 || strings.ContainsAny(filename, "/\\") || strings.IndexFunc(filename, unicode.IsControl) >= 0 {
				fail(w, 400, "Invalid filename")
				return
			}
			if q.Get("voice") == "1" {
				ext = ""
				if len(b) <= 2<<20 && len(b) >= 4 {
					if bytes.Equal(b[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) {
						ext = "webm"
					}
					if bytes.Equal(b[:4], []byte("OggS")) {
						ext = "ogg"
					}
				}
				if ext == "" {
					fail(w, 415, "Unsupported voice note or file exceeds 2 MiB")
					return
				}
			}
			if ext == "" {
				fail(w, 415, "Choose PDF, JPEG, PNG, MP4 or WebM video")
				return
			}
			if m, ok := p.post(w, id, to, "", ext, "", b, replyTo, filename); ok {
				reply(w, 200, m)
			}
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		text := strings.TrimSpace(string(b))
		if e != nil || text == "" || len([]rune(text)) > 4096 {
			fail(w, 400, "Use 1–4096 characters")
			return
		}
		if m, ok := p.post(w, id, to, text, "", "", nil, replyTo, ""); ok {
			reply(w, 200, m)
		}
	default:
		fail(w, 404, "Unknown operation")
	}
}
func (p *pilot) api(w http.ResponseWriter, r *http.Request) {
	for _, u := range p.people {
		if !u.Business || !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte("Bearer "+u.token)) {
			continue
		}
		if r.URL.Path == "/v21.0/9"+u.ID+"/subscribed_apps" {
			p.subscription(w, r, u.ID)
			return
		}
		phone := obj{"id": u.ID, "display_phone_number": u.ID, "verified_name": u.Name}
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, "/v21.0/") {
		case "GET " + u.ID:
			reply(w, 200, phone)
		case "GET 9" + u.ID + "/phone_numbers":
			reply(w, 200, obj{"data": []obj{phone}})
		case "POST " + u.ID + "/messages":
			var v struct {
				Product  string `json:"messaging_product"`
				Type, To string
				Text     struct{ Body string }
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&v) != nil || v.Product != "whatsapp" || v.Type != "text" || strings.TrimSpace(v.Text.Body) == "" || len([]rune(v.Text.Body)) > 4096 || p.people[v.To] == nil || u.ID == v.To || len(p.messages) >= 5000 {
				fail(w, 400, "Use a local test contact and text")
				return
			}
			if p.blocked(u.ID, v.To) {
				fail(w, 403, "Conversation unavailable")
				return
			}
			k := r.Header.Get("Idempotency-Key")
			if len(k) > 128 {
				fail(w, 400, "Key too long")
				return
			}
			if k != "" {
				k = u.ID + "|" + v.To + "|" + k
			}
			i := p.seen[k]
			if i == 0 {
				m, ok := p.post(w, u.ID, v.To, v.Text.Body, "", k, nil, 0, "")
				if !ok {
					return
				}
				i = m.ID
			} else if p.messages[i-1].Text != v.Text.Body {
				fail(w, 409, "Key already used for another message")
				return
			}
			reply(w, 200, obj{"messaging_product": "whatsapp", "contacts": []obj{{"input": v.To, "wa_id": v.To}}, "messages": []obj{{"id": fmt.Sprintf("local.%d", i)}}})
		default:
			fail(w, 404, "Not supported in web pilot")
		}
		return
	}
	fail(w, 401, "Invalid test token")
}
