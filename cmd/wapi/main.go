// Wapi local API gateway. Each process belongs to a single business.
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type obj = map[string]any
type Config struct {
	PhoneID, BusinessID, Phone, Name, Token, VerifyToken, AppSecret string
	Server, MatrixToken, Bot, Callback                              string
	Customers                                                       map[string]Customer
}
type Customer struct{ Room, User string }
type Gateway struct {
	Config
	mu     sync.Mutex
	active bool
	media  map[string]upload
}

var client = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func safe(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))
}
func digits(s string) bool { ok, _ := regexp.MatchString("^[0-9]{1,20}$", s); return ok }
func (c Config) valid() bool {
	if !digits(c.PhoneID) || !digits(c.BusinessID) || c.PhoneID == c.BusinessID || len(c.Token) < 32 || len(c.VerifyToken) < 24 || len(c.AppSecret) < 32 || c.Token == c.VerifyToken || c.Token == c.AppSecret || c.AppSecret == c.VerifyToken || !safe(c.Server) || !safe(c.Callback) || c.MatrixToken == "" || !strings.HasPrefix(c.Bot, "@") || len(c.Customers) == 0 {
		return false
	}
	rooms := map[string]bool{}
	for n, x := range c.Customers {
		if !digits(n) || rooms[x.Room] || !strings.HasPrefix(x.Room, "!") || !strings.HasPrefix(x.User, "@") || x.User == c.Bot {
			return false
		}
		rooms[x.Room] = true
	}
	return true
}
func (g *Gateway) matrix(ctx context.Context, method, path string, body, out any) error {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	r, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(g.Server, "/")+"/_matrix/client/v3/"+path, bytes.NewReader(data))
	if e != nil {
		return e
	}
	r.Header.Set("Authorization", "Bearer "+g.MatrixToken)
	r.Header.Set("Content-Type", "application/json")
	res, e := client.Do(r)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("Matrix HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

type event struct {
	ID           string `json:"event_id"`
	Sender, Type string
	Key          string `json:"state_key"`
	Time         int64  `json:"origin_server_ts"`
	Content      struct {
		Membership, Body, Msgtype string
		Rule                      string `json:"join_rule"`
	}
}

func room(x Customer) string { return "rooms/" + url.PathEscape(x.Room) + "/" }

// Reject ordinary encrypted chats, public rooms and unexpected members.
func (g *Gateway) allowed(ctx context.Context, x Customer) bool {
	var state []event
	if g.matrix(ctx, "GET", room(x)+"state", nil, &state) != nil {
		return false
	}
	members := map[string]bool{}
	private := false
	for _, s := range state {
		switch s.Type {
		case "m.room.encryption":
			return false
		case "m.room.join_rules":
			private = s.Content.Rule == "invite"
		case "m.room.member":
			if s.Content.Membership == "join" || s.Content.Membership == "invite" {
				members[s.Key] = s.Content.Membership == "join"
			}
		}
	}
	return private && len(members) == 2 && members[g.Bot] && members[x.User]
}
func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, obj{"error": obj{"message": msg, "code": status, "type": "WapiError"}})
}
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/health" {
		reply(w, 200, obj{"service": "Wapi", "mode": "local"})
		return
	}
	if !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte("Bearer "+g.Token)) {
		fail(w, 401, "Invalid Wapi token")
		return
	}
	p := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(p) < 2 || p[0] != "v21.0" {
		fail(w, 404, "Unknown version")
		return
	}
	action := r.Method + " " + strings.Join(p[1:], "/")
	phone := obj{"id": g.PhoneID, "display_phone_number": g.Phone, "verified_name": g.Name}
	switch action {
	case "GET " + g.PhoneID:
		reply(w, 200, phone)
	case "GET " + g.BusinessID + "/phone_numbers":
		reply(w, 200, obj{"data": []any{phone}})
	case "GET " + g.BusinessID + "/subscribed_apps":
		g.mu.Lock()
		a := g.active
		g.mu.Unlock()
		l := []any{}
		if a {
			l = append(l, obj{"whatsapp_business_api_data": obj{"id": g.BusinessID, "name": "Wapi"}})
		}
		reply(w, 200, obj{"data": l})
	case "POST " + g.BusinessID + "/subscribed_apps":
		if !g.challenge(r.Context()) {
			fail(w, 502, "Webhook challenge failed")
			return
		}
		g.mu.Lock()
		g.active = true
		g.mu.Unlock()
		reply(w, 200, obj{"success": true})
	case "POST " + g.PhoneID + "/media":
		g.uploadMedia(w, r)
	case "POST " + g.PhoneID + "/messages":
		g.send(w, r)
	default:
		fail(w, 404, "Unsupported operation")
	}
}
func (g *Gateway) send(w http.ResponseWriter, r *http.Request) {
	var v struct {
		To, Type        string
		Product         string `json:"messaging_product"`
		Image, Document *mediaRef
		Text            *struct {
			Body    string
			Preview bool `json:"preview_url"`
		}
		Recipient string `json:"recipient_type"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(&struct{}{}) != io.EOF || v.Product != "whatsapp" || (v.Recipient != "" && v.Recipient != "individual") {
		fail(w, 400, "Invalid message")
		return
	}
	var payload obj
	switch {
	case v.Type == "text" && v.Text != nil && v.Image == nil && v.Document == nil && strings.TrimSpace(v.Text.Body) != "" && len([]rune(v.Text.Body)) <= 4096:
		payload = obj{"msgtype": "m.text", "body": v.Text.Body}
	case v.Type == "image" && v.Text == nil && v.Document == nil:
		payload = g.attachment(v.Type, v.Image)
	case v.Type == "document" && v.Text == nil && v.Image == nil:
		payload = g.attachment(v.Type, v.Document)
	}
	if payload == nil {
		fail(w, 400, "Invalid text or attachment ID")
		return
	}
	n := strings.TrimPrefix(v.To, "+")
	x, ok := g.Customers[n]
	if !ok || !g.allowed(r.Context(), x) {
		fail(w, 403, "No approved business room")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		key = rand.Text()
	}
	tx := fmt.Sprintf("%x", sha256.Sum256([]byte(g.BusinessID+"|"+n+"|"+key)))
	var result struct {
		ID string `json:"event_id"`
	}
	e := g.matrix(r.Context(), "PUT", room(x)+"send/m.room.message/"+tx, payload, &result)
	if e != nil || result.ID == "" {
		fail(w, 502, "Matrix send failed")
		return
	}
	reply(w, 200, obj{"messaging_product": "whatsapp", "contacts": []obj{{"input": v.To, "wa_id": n}}, "messages": []obj{{"id": result.ID}}})
}
func (g *Gateway) challenge(ctx context.Context) bool {
	u, e := url.Parse(g.Callback)
	if e != nil {
		return false
	}
	q := u.Query()
	nonce := rand.Text()
	q.Set("hub.mode", "subscribe")
	q.Set("hub.verify_token", g.VerifyToken)
	q.Set("hub.challenge", nonce)
	u.RawQuery = q.Encode()
	r, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if e != nil {
		return false
	}
	res, e := client.Do(r)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 512))
	return e == nil && res.StatusCode == 200 && string(b) == nonce
}
func main() {
	mode := "serve"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if mode == "web" {
		runWeb()
		return
	}
	if mode == "init" {
		if err := initConfig(); err != nil {
			log.Fatal(err)
		}
		log.Print("Created local/config.json. Set dedicated Matrix credentials, room and callback before running check.")
		return
	}
	if mode != "serve" && mode != "check" {
		log.Fatal("Usage: wapi [init|check|serve|web]")
	}
	data, e := os.ReadFile("local/config.json")
	var c Config
	if e != nil || json.Unmarshal(data, &c) != nil || !c.complete() {
		log.Fatal("Invalid local/config.json. See README.")
	}
	g := &Gateway{Config: c}
	var me struct {
		ID string `json:"user_id"`
	}
	if g.matrix(context.Background(), "GET", "account/whoami", nil, &me) != nil || me.ID != c.Bot {
		log.Fatal("Check the dedicated business Matrix account")
	}
	if mode == "check" {
		if err := g.check(context.Background()); err != nil {
			log.Fatal(err)
		}
		return
	}
	go g.receive()
	s := http.Server{Addr: "127.0.0.1:8787", Handler: g, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("Wapi listening on http://127.0.0.1:8787")
	if e = s.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}
