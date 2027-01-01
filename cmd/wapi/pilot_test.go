package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestInit(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("config.example.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := initConfig(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("local/config.json")
	var c Config
	if err != nil || json.Unmarshal(data, &c) != nil || len(c.Token) != 64 || c.Token == c.AppSecret || c.VerifyToken == c.Token || c.complete() {
		t.Fatal("bad defaults")
	}
	if initConfig() == nil {
		t.Fatal("overwrote configuration")
	}
}
func TestMedia(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bot" {
			t.Error("bad credentials")
		}
		switch {
		case r.URL.Path == "/_matrix/media/v3/upload":
			fmt.Fprint(w, `{"content_uri":"mxc://test/file"}`)
		case strings.HasSuffix(r.URL.Path, "/state"):
			fmt.Fprint(w, `[{"type":"m.room.join_rules","content":{"join_rule":"invite"}},{"type":"m.room.member","state_key":"@a","content":{"membership":"join"}},{"type":"m.room.member","state_key":"@b","content":{"membership":"join"}}]`)
		case r.Method == "PUT":
			var payload obj
			if json.NewDecoder(r.Body).Decode(&payload) != nil || payload["url"] != "mxc://test/file" || payload["msgtype"] != "m.file" {
				t.Error("bad file event")
			}
			fmt.Fprint(w, `{"event_id":"$msg"}`)
		default:
			t.Error("unexpected request")
		}
	}))
	defer stub.Close()
	g := Gateway{Config: Config{Server: stub.URL, PhoneID: "1", Token: "test", Bot: "@a", MatrixToken: "bot", Customers: map[string]Customer{"2": {"!room", "@b"}}}}
	send := func(body string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("messaging_product", "whatsapp")
		f, _ := mw.CreateFormFile("file", "x.pdf")
		fmt.Fprint(f, body)
		mw.Close()
		r := httptest.NewRequest("POST", "/v21.0/1/media", &buf)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	if send("unsupported").Code != 415 {
		t.Fatal("content type")
	}
	if send(strings.Repeat("x", maxMedia+1)).Code != 413 {
		t.Fatal("size cap")
	}
	w := send("%PDF-1.7\n")
	var ref mediaRef
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ref) != nil || ref.ID == "" {
		t.Fatal("upload")
	}
	if g.attachment("image", &ref) != nil {
		t.Fatal("type mismatch")
	}
	r := httptest.NewRequest("POST", "/v21.0/1/messages", strings.NewReader(fmt.Sprintf(`{"to":"2","messaging_product":"whatsapp","type":"document","document":{"id":%q}}`, ref.ID)))
	r.Header.Set("Authorization", "Bearer test")
	out := httptest.NewRecorder()
	g.ServeHTTP(out, r)
	if out.Code != 200 {
		t.Fatal(out.Body.String())
	}
	g.media[ref.ID] = upload{Kind: "document", Expires: time.Now().Add(-time.Minute)}
	if g.attachment("document", &ref) != nil {
		t.Fatal("expired id")
	}
}
