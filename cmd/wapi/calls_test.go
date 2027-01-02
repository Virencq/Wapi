package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestCallHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web.db")
	p := newPilot()
	if err := p.open(path); err != nil {
		t.Fatal(err)
	}
	p.people["1"] = &person{ID: "1"}
	p.people["2"] = &person{ID: "2"}
	p.people["3"] = &person{ID: "3"}
	const id = "11111111-1111-4111-8111-111111111111"
	send := func(from, to, data string, status int) {
		p.sessions[from] = session{id: from, expires: time.Now().Add(time.Hour)}
		request(t, p, from, "POST", "/app/signal?to="+to, data, status)
	}
	send("1", "2", `{"id":"`+id+`","desc":{"type":"offer","sdp":"offer"}}`, 200)
	send("3", "2", `{"id":"`+id+`","end":true}`, 403)
	send("1", "2", `{"id":"`+id+`","end":true}`, 200)
	if err := p.db.Close(); err != nil {
		t.Fatal(err)
	}
	p = newPilot()
	if err := p.open(path); err != nil {
		t.Fatal(err)
	}
	defer p.db.Close()
	if got := p.callList("2", ""); len(got) != 1 || !missed(got[0], "2") || missed(got[0], "1") {
		t.Fatal("missed call lost")
	}
	if len(p.callList("3", "")) != 0 {
		t.Fatal("private call leaked")
	}
	b, err := json.Marshal(fmtCalls(p.callList("2", ""), "2"))
	if err != nil || len(b) == 0 {
		t.Fatal(err)
	}
}
