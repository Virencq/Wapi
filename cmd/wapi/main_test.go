package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRooms(t *testing.T) {
	for _, tc := range []struct {
		name, rule, extra string
		pass              bool
	}{
		{"approved", "invite", "", true},
		{"public", "public", "", false},
		{"encrypted", "invite", `,{"type":"m.room.encryption"}`, false},
		{"extra guest", "invite", `,{"type":"m.room.member","state_key":"@other","content":{"membership":"invite"}}`, false},
		{"extra member", "invite", `,{"type":"m.room.member","state_key":"@other","content":{"membership":"join"}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `[{"type":"m.room.join_rules","content":{"join_rule":%q}},{"type":"m.room.member","state_key":"@bot","content":{"membership":"join"}},{"type":"m.room.member","state_key":"@customer","content":{"membership":"join"}}%s]`, tc.rule, tc.extra)
			}))
			defer s.Close()
			g := Gateway{Config: Config{Server: s.URL, Bot: "@bot"}}
			if g.allowed(context.Background(), Customer{"!room", "@customer"}) != tc.pass {
				t.Fatal("wrong access decision")
			}
		})
	}
}
func TestGateway(t *testing.T) {
	g := Gateway{Config: Config{Token: "local-test", PhoneID: "123", BusinessID: "456"}}
	for _, tc := range []struct {
		method, path, token, data string
		code                      int
	}{
		{"GET", "123", "", "", 401}, {"GET", "456/phone_numbers", "local-test", "", 200}, {"GET", "457/phone_numbers", "local-test", "", 404},
		{"POST", "123/messages", "local-test", `{"type":"text","messaging_product":"whatsapp","text":{"body":"test"},"to":"1000"}`, 403},
		{"POST", "123/messages", "local-test", `{"type":"video"}`, 400},
		{"POST", "123/register", "local-test", "{}", 404},
	} {
		r := httptest.NewRequest(tc.method, "/v21.0/"+tc.path, strings.NewReader(tc.data))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%s got %d want %d", tc.path, w.Code, tc.code)
		}
	}
}
func TestChallenge(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "wrong") }))
	defer s.Close()
	g := Gateway{Config: Config{Callback: s.URL}}
	if g.challenge(context.Background()) {
		t.Fatal("accepted wrong challenge")
	}
}
func TestURLs(t *testing.T) {
	if !safe("http://127.0.0.1:8008") || safe("http://example.org") || safe("https://user@example.org") || safe("file:///tmp/pass") {
		t.Fatal("URL policy")
	}
}
