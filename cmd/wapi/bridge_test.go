package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

func TestBridgeConfiguration(t *testing.T) {
	t.Setenv("WAPI_BRIDGE_BUSINESS", "10001")
	t.Setenv("WAPI_BRIDGE_SECRET", strings.Repeat("x", 32))
	for _, u := range []string{"http://localhost:3000/hook", "http://127.0.0.1:3000/hook?secret=x", "https://example.com/hook", "http://127.0.0.1/hook"} {
		t.Setenv("WAPI_BRIDGE_URL", u)
		if _, e := loadBridge(); e == nil {
			t.Fatalf("accepted %s", u)
		}
	}
	t.Setenv("WAPI_BRIDGE_URL", "http://127.0.0.1:3000/hook")
	if _, e := loadBridge(); e != nil {
		t.Fatal(e)
	}
}
func TestBridgeRetryAndRestart(t *testing.T) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	var count atomic.Int32
	captured := make(chan string, 1)
	key := strings.Repeat("z", 32)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write(b)
		if r.Header.Get("X-Hub-Signature-256") != fmt.Sprintf("sha256=%x", mac.Sum(nil)) {
			t.Error("signature invalid")
		}
		if count.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		captured <- string(b)
		w.WriteHeader(200)
	})}
	go server.Serve(l)
	defer server.Close()
	path := filepath.Join(t.TempDir(), "web.db")
	p := newPilot()
	if e = p.open(path); e != nil {
		t.Fatal(e)
	}
	p.people["10001"] = &person{ID: "10001", Name: "Business", Business: true}
	p.people["10002"] = &person{ID: "10002", Name: "Customer"}
	p.bridge = &bridgeConfig{"10001", "http://" + l.Addr().String() + "/hook", key}
	p.Lock()
	_, ok := p.post(httptest.NewRecorder(), "10002", "10001", "test", "", "", nil, 0, "")
	p.Unlock()
	if !ok {
		t.Fatal("post failed")
	}
	if e = p.db.Close(); e != nil {
		t.Fatal(e)
	}
	p = newPilot()
	if e = p.open(path); e != nil {
		t.Fatal(e)
	}
	defer p.db.Close()
	p.bridge = &bridgeConfig{"10001", "http://" + l.Addr().String() + "/hook", key}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.startBridge(ctx)
	select {
	case body := <-captured:
		if !strings.Contains(body, "wapi.10001.1") || !strings.Contains(body, "test") {
			t.Fatal("bad body")
		}
	case <-time.After(8 * time.Second):
		t.Fatal("not retried")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		empty := false
		p.db.View(func(tx *bolt.Tx) error {
			k, _ := tx.Bucket([]byte("outbox")).Cursor().First()
			empty = k == nil
			return nil
		})
		if empty {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("outbox not acknowledged")
}
