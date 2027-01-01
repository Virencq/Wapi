package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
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
	From, To, Text, File, Time string
}
type session struct {
	id      string
	expires time.Time
}
type pilot struct {
	sync.Mutex
	people   map[string]*person
	sessions map[string]session
	messages []message
	files    map[string][]byte
	signals  map[string][]json.RawMessage
	seen     map[string]int
	used     int
}

func newPilot() *pilot {
	return &pilot{people: map[string]*person{}, sessions: map[string]session{}, files: map[string][]byte{}, signals: map[string][]json.RawMessage{}, seen: map[string]int{}}
}
func runWeb() {
	p := newPilot()
	assets, _ := fs.Sub(webFiles, "web")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(assets))
	mux.Handle("/app/", p)
	mux.Handle("/v21.0/", p)
	s := http.Server{Addr: "127.0.0.1:8080", ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:8080" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://127.0.0.1:8080") {
			http.Error(w, "Use http://127.0.0.1:8080", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})}
	log.Print("Wapi test workspace http://127.0.0.1:8080 — temporary accounts, no real data")
	log.Fatal(s.ListenAndServe())
}
func (p *pilot) post(a, b, text, file string) message {
	m := message{len(p.messages) + 1, a, b, text, file, time.Now().Format(time.RFC3339)}
	p.messages = append(p.messages, m)
	return m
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
			p.people[found.ID] = found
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
		reply(w, 200, true)
	case "GET /app/settings":
		if !me.Business {
			fail(w, 403, "Business only")
			return
		}
		reply(w, 200, obj{"PhoneID": id, "BusinessID": "9" + id, "Token": me.token})
	case "POST /app/rotate":
		if !me.Business {
			fail(w, 403, "Business only")
			return
		}
		me.token = secret()
		reply(w, 200, true)
	case "GET /app/state":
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
		reply(w, 200, obj{"me": me, "people": p.people, "messages": list, "signals": signals, "cursor": len(p.messages)})
	case "GET /app/file":
		i, _ := strconv.Atoi(q.Get("id"))
		if i > 0 && i <= len(p.messages) {
			m := p.messages[i-1]
			if m.File != "" && (m.From == id || m.To == id) {
				w.Header().Set("Content-Disposition", "attachment; filename=wapi."+m.File)
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Write(p.files[m.File+strconv.Itoa(i)])
				return
			}
		}
		fail(w, 404, "File unavailable")
	case "POST /app/send", "POST /app/signal":
		if p.people[to] == nil || to == id {
			fail(w, 400, "Choose someone")
			return
		}
		if route == "POST /app/signal" {
			raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
			if e != nil || !json.Valid(raw) || len(p.signals[to]) >= 25 {
				fail(w, 400, "Call unavailable")
				return
			}
			sig, _ := json.Marshal(obj{"from": id, "data": json.RawMessage(raw)})
			p.signals[to] = append(p.signals[to], sig)
			reply(w, 200, true)
			return
		}
		if len(p.messages) >= 5000 {
			fail(w, 409, "Restart to reset test workspace")
			return
		}
		if q.Has("file") {
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMedia))
			if e != nil || p.used+len(b) > 64<<20 {
				fail(w, 413, "8 MiB per file, 64 MiB per test workspace")
				return
			}
			ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "application/pdf": "pdf"}[http.DetectContentType(b)]
			if ext == "" {
				fail(w, 415, "Choose PDF, JPEG or PNG")
				return
			}
			m := p.post(id, to, "", ext)
			p.files[ext+strconv.Itoa(m.ID)] = b
			p.used += len(b)
			reply(w, 200, m)
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		text := strings.TrimSpace(string(b))
		if e != nil || text == "" || len([]rune(text)) > 4096 {
			fail(w, 400, "Use 1–4096 characters")
			return
		}
		reply(w, 200, p.post(id, to, text, ""))
	default:
		fail(w, 404, "Unknown operation")
	}
}
func (p *pilot) api(w http.ResponseWriter, r *http.Request) {
	for _, u := range p.people {
		if !u.Business || !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte("Bearer "+u.token)) {
			continue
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
			k := r.Header.Get("Idempotency-Key")
			i := p.seen[u.ID+"|"+v.To+"|"+k]
			if k == "" || i == 0 {
				i = p.post(u.ID, v.To, v.Text.Body, "").ID
				if k != "" {
					p.seen[u.ID+"|"+v.To+"|"+k] = i
				}
			}
			reply(w, 200, obj{"messaging_product": "whatsapp", "contacts": []obj{{"input": v.To, "wa_id": v.To}}, "messages": []obj{{"id": fmt.Sprintf("local.%d", i)}}})
		default:
			fail(w, 404, "Not supported in web pilot")
		}
		return
	}
	fail(w, 401, "Invalid test token")
}
