package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The receiver has no external destination. Exercise the Matrix gateway's actual
// challenge and signing code over loopback with one ephemeral key per business.
type hookCheck struct {
	gateway    *Gateway
	mu         sync.Mutex
	enabled    bool
	last       string
	generation int
}

func (p *pilot) startReceiver() (func(), error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p.receiver = "http://" + l.Addr().String() + "/"
	s := &http.Server{Handler: http.HandlerFunc(p.receiveTest), ReadTimeout: 4 * time.Second, WriteTimeout: 4 * time.Second, IdleTimeout: 15 * time.Second}
	go s.Serve(l)
	return func() { s.Close() }, nil
}
func (p *pilot) hook(id string) *hookCheck {
	if p.hooks[id] == nil {
		p.hooks[id] = &hookCheck{gateway: &Gateway{Config: Config{PhoneID: id, Phone: id, BusinessID: "9" + id, Callback: p.receiver + id, VerifyToken: secret(), AppSecret: secret()}}}
	}
	return p.hooks[id]
}
func (p *pilot) receiveTest(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/")
	p.Lock()
	h := p.hooks[id]
	p.Unlock()
	if h == nil {
		w.WriteHeader(404)
		return
	}
	cfg := h.gateway.Config
	if r.Method == "GET" {
		q := r.URL.Query()
		if q.Get("hub.mode") != "subscribe" || !hmac.Equal([]byte(q.Get("hub.verify_token")), []byte(cfg.VerifyToken)) {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, q.Get("hub.challenge"))
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	if e != nil {
		w.WriteHeader(413)
		return
	}
	mac := hmac.New(sha256.New, []byte(cfg.AppSecret))
	mac.Write(raw)
	if !hmac.Equal([]byte(r.Header.Get("X-Hub-Signature-256")), []byte(fmt.Sprintf("sha256=%x", mac.Sum(nil)))) || !json.Valid(raw) {
		w.WriteHeader(403)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.enabled {
		w.WriteHeader(409)
		return
	}
	h.last = string(raw)
	w.WriteHeader(200)
}

// Caller holds the pilot lock. Never wait for an HTTP callback with it held.
func (p *pilot) subscription(w http.ResponseWriter, r *http.Request, id string) {
	h := p.hook(id)
	switch r.Method {
	case "GET":
		h.mu.Lock()
		active := h.enabled
		h.mu.Unlock()
		data := []obj{}
		if active {
			data = append(data, obj{"whatsapp_business_api_data": obj{"id": "9" + id, "name": "Wapi loopback"}})
		}
		reply(w, 200, obj{"data": data})
	case "DELETE":
		h.mu.Lock()
		h.generation++
		h.enabled = false
		h.last = ""
		h.mu.Unlock()
		reply(w, 200, obj{"success": true})
	case "POST":
		if p.receiver == "" {
			fail(w, 503, "Local receiver unavailable")
			return
		}
		token := p.people[id].token
		h.mu.Lock()
		version := h.generation
		h.mu.Unlock()
		p.Unlock()
		ok := h.gateway.challenge(r.Context())
		p.Lock()
		h.mu.Lock()
		defer h.mu.Unlock()
		if !ok || token != p.people[id].token || h.generation != version {
			fail(w, 502, "Local challenge failed")
			return
		}
		h.enabled = true
		reply(w, 200, obj{"success": true})
	default:
		fail(w, 405, "Unknown operation")
	}
}
func (p *pilot) inspect(m message) {
	h := p.hooks[m.To]
	if h == nil || m.File != "" {
		return
	}
	h.mu.Lock()
	active := h.enabled
	h.mu.Unlock()
	if !active {
		return
	}
	e := event{ID: fmt.Sprintf("local.%d", m.ID), Sender: p.people[m.From].Name}
	when, _ := time.Parse(time.RFC3339, m.Time)
	e.Time = when.UnixMilli()
	e.Content.Body = m.Text
	go h.gateway.deliver(context.Background(), m.From, e)
}
