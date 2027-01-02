package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func request(t *testing.T, p *pilot, auth, method, path, data string, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(data))
	r.Header.Set("X-Wapi", "1")
	if strings.HasPrefix(path, "/app/") {
		r.AddCookie(&http.Cookie{Name: "wapi", Value: auth})
	} else {
		r.Header.Set("Authorization", "Bearer "+auth)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s gave %d, want %d", method, path, w.Code, status)
	}
	return w
}
func TestWebPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	p := newPilot()
	if e := p.open(path); e != nil {
		t.Fatal(e)
	}
	defer func() { p.db.Close() }()
	shop := `{"Name":"Store","Password":"demo-pass","Business":true}`
	buyer := `{"Name":"Customer","Password":"test-pass"}`
	login := func(op, data string) string {
		w := request(t, p, "", "POST", "/app/"+op, data, 200)
		return w.Result().Cookies()[0].Value
	}
	a, b := login("signup", shop), login("signup", buyer)
	old := p.people["10001"].token
	request(t, p, a, "POST", "/app/replies", `["Private draft"]`, 200)
	request(t, p, b, "POST", "/app/replies", `["wrong"]`, 403)
	request(t, p, b, "POST", "/app/thread?to=10001", `{"Status":"done"}`, 403)
	request(t, p, b, "POST", "/app/thread?to=10001", `{"Notes":"intrusion"}`, 403)
	request(t, p, a, "POST", "/app/thread?to=10002", `{"Notes":"Private quotation","Pinned":true,"FollowUp":"2027-01-03T10:00:00Z"}`, 200)
	request(t, p, a, "POST", "/app/thread?to=10002", `{"FollowUp":"bad"}`, 400)
	request(t, p, b, "POST", "/app/send?to=10001", "नमस्ते", 200)
	request(t, p, a, "POST", "/app/thread?to=10002", `{"Read":1,"Status":"follow"}`, 200)
	file := "%PDF-1.4\n"
	request(t, p, a, "POST", "/app/send?to=10002&file&name=quote%20table.pdf", file, 200)
	request(t, p, a, "POST", "/app/send?to=10002&file&name=..%2Fsecret", file, 400)
	voice := string([]byte{0x1a, 0x45, 0xdf, 0xa3, 1, 2, 3})
	request(t, p, a, "POST", "/app/send?to=10002&file&voice=1", voice, 200)
	request(t, p, a, "POST", "/app/send?to=10002&file&voice=1", file, 415)
	if len(p.files) != 0 {
		t.Fatal("persistent mode retained attachments")
	}
	request(t, p, b, "POST", "/app/thread?to=10001", `{"Blocked":true}`, 200)
	if err := p.db.Close(); err != nil {
		t.Fatal(err)
	}
	p = newPilot()
	if err := p.open(path); err != nil {
		t.Fatal(err)
	}
	request(t, p, a, "GET", "/app/state", "", 401)
	request(t, p, old, "GET", "/v21.0/10001", "", 401)
	a, b = login("login", shop), login("login", buyer)
	token := p.people["10001"].token
	state := request(t, p, b, "GET", "/app/state", "", 200)
	for _, s := range []string{"Private draft", "Private quotation", token, "follow", "test-pass"} {
		if bytes.Contains(state.Body.Bytes(), []byte(s)) {
			t.Fatal("private info exposed")
		}
	}
	if !bytes.Contains(state.Body.Bytes(), []byte("नमस्ते")) {
		t.Fatal("lost message")
	}
	if p.threads["10001:10002"].Notes != "Private quotation" || !p.threads["10001:10002"].Pinned || p.threads["10001:10002"].FollowUp != "2027-01-03T10:00:00Z" {
		t.Fatal("private details lost")
	}
	if p.threads["10001:10002"].Read != 1 || p.threads["10001:10002"].Status != "follow" || p.replies["10001"][0] != "Private draft" {
		t.Fatal("lost workflow")
	}
	download := request(t, p, b, "GET", "/app/file?id=2", "", 200)
	if !strings.Contains(download.Header().Get("Content-Disposition"), "quote table.pdf") {
		t.Fatal("filename lost")
	}
	if download.Body.String() != file {
		t.Fatal("lost attachment")
	}
	if request(t, p, b, "GET", "/app/file?id=3", "", 200).Body.String() != voice {
		t.Fatal("voice note lost")
	}
	third := login("signup", `{"Name":"Other","Password":"demo-pass"}`)
	request(t, p, third, "GET", "/app/file?id=2", "", 404)
	request(t, p, third, "GET", "/app/file?id=3", "", 404)
	request(t, p, third, "POST", "/app/send?to=10001&reply=1", "No", 403)
	request(t, p, a, "POST", "/app/send?to=10002", "No", 403)
	request(t, p, a, "POST", "/app/signal?to=10002", "{}", 403)
	msg := `{"messaging_product":"whatsapp","to":"10002","type":"text","text":{"body":"Reply"}}`
	request(t, p, token, "POST", "/v21.0/10001/messages", msg, 403)
	request(t, p, b, "POST", "/app/thread?to=10001", `{"Blocked":false}`, 200)
	request(t, p, a, "POST", "/app/send?to=10002&reply=999", "No", 400)
	request(t, p, token, "POST", "/v21.0/10001/messages", msg, 200)
	request(t, p, a, "POST", "/app/rotate", "", 200)
	request(t, p, token, "POST", "/v21.0/10001/messages", msg, 401)
}
func TestNotify(t *testing.T) {
	p := newPilot()
	a, b, c := p.watch("a").changed, p.watch("b").changed, p.watch("c").changed
	p.notify("a", "b")
	for _, ch := range []chan struct{}{a, b} {
		select {
		case <-ch:
		default:
			t.Fatal("no notification")
		}
	}
	select {
	case <-c:
		t.Fatal("unrelated conversation notified")
	default:
	}
}
func TestLocalAPIRetry(t *testing.T) {
	p := newPilot()
	p.people["1"] = &person{ID: "1", Business: true, token: "private"}
	p.people["2"] = &person{ID: "2"}
	send := func(body string) int {
		data, _ := json.Marshal(obj{"messaging_product": "whatsapp", "type": "text", "text": obj{"body": body}, "to": "2"})
		r := httptest.NewRequest("POST", "/v21.0/1/messages", bytes.NewReader(data))
		r.Header.Set("Authorization", "Bearer private")
		r.Header.Set("Idempotency-Key", "abc")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w.Code
	}
	if send("Hello") != 200 || send("Hello") != 200 || send("Different") != 409 || len(p.messages) != 1 {
		t.Fatal("retry deduplication failed")
	}
}

func TestLoopbackWebhook(t *testing.T) {
	p := newPilot()
	stop, err := p.startReceiver()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	p.people["10001"] = &person{ID: "10001", Name: "Business", Business: true, token: "secret"}
	p.people["10002"] = &person{ID: "10002", Name: "Customer"}
	request(t, p, "secret", "POST", "/v21.0/910001/subscribed_apps", "", 200)
	p.Lock()
	_, ok := p.post(httptest.NewRecorder(), "10002", "10001", "Hello webhook", "", "", nil, 0, "")
	p.Unlock()
	if !ok {
		t.Fatal("post failed")
	}
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		p.Lock()
		h := p.hooks["10001"]
		h.mu.Lock()
		last := h.last
		h.mu.Unlock()
		p.Unlock()
		if strings.Contains(last, "Hello webhook") {
			request(t, p, "secret", "DELETE", "/v21.0/910001/subscribed_apps", "", 200)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("signed webhook not received")
}
