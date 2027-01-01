package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

func (g *Gateway) deliver(ctx context.Context, n string, m event) bool {
	value := obj{"messaging_product": "whatsapp", "metadata": obj{"phone_number_id": g.PhoneID, "display_phone_number": g.Phone}, "contacts": []obj{{"wa_id": n, "profile": obj{"name": m.Sender}}}, "messages": []obj{{"from": n, "timestamp": strconv.FormatInt(m.Time/1000, 10), "id": m.ID, "type": "text", "text": obj{"body": m.Content.Body}}}}
	b, _ := json.Marshal(obj{"object": "whatsapp_business_account", "entry": []obj{{"id": g.BusinessID, "changes": []obj{{"field": "messages", "value": value}}}}})
	mac := hmac.New(sha256.New, []byte(g.AppSecret))
	mac.Write(b)
	r, err := http.NewRequestWithContext(ctx, "POST", g.Callback, bytes.NewReader(b))
	if err != nil {
		return false
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Hub-Signature-256", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	res, err := client.Do(r)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode/100 == 2
}

type batch struct {
	Next  string `json:"next_batch"`
	Rooms struct {
		Join map[string]struct {
			Timeline struct {
				Limited bool
				Events  []event
			}
		}
	}
}

func (g *Gateway) step(ctx context.Context, since string) (string, error) {
	rooms := []string{}
	for _, x := range g.Customers {
		rooms = append(rooms, x.Room)
	}
	limit := 100
	timeout := "5000"
	if since == "" {
		limit = 0
		timeout = "0"
	}
	filter, _ := json.Marshal(obj{"room": obj{"rooms": rooms, "state": obj{"types": []string{}}, "timeline": obj{"types": []string{"m.room.message"}, "limit": limit}}})
	q := url.Values{"filter": {string(filter)}, "timeout": {timeout}}
	if since != "" {
		q.Set("since", since)
	}
	var b batch
	err := g.matrix(ctx, "GET", "sync?"+q.Encode(), nil, &b)
	if err != nil || b.Next == "" {
		return since, fmt.Errorf("sync unavailable")
	}
	if since == "" {
		return b.Next, nil
	} // never export historical messages on initial setup
	for n, x := range g.Customers {
		t := b.Rooms.Join[x.Room].Timeline
		if t.Limited {
			return since, fmt.Errorf("sync gap: reconcile before resuming")
		}
		for _, m := range t.Events {
			if m.Sender != x.User || m.Type != "m.room.message" || m.Content.Msgtype != "m.text" || m.ID == "" {
				continue
			}
			if !g.allowed(ctx, x) || !g.deliver(ctx, n, m) {
				return since, fmt.Errorf("room or webhook rejected delivery")
			}
		}
	}
	return b.Next, nil
}
func (g *Gateway) receive() {
	path := "local/" + g.BusinessID + "-" + g.PhoneID + ".cursor"
	data, e := os.ReadFile(path)
	if e != nil && !os.IsNotExist(e) {
		log.Print("Cannot read cursor")
		return
	}
	since := string(data)
	for {
		g.mu.Lock()
		on := g.active
		g.mu.Unlock()
		if !on {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		next, err := g.step(context.Background(), since)
		if err != nil {
			log.Print(err)
			time.Sleep(4 * time.Second)
			continue
		}
		if next != since {
			if os.WriteFile(path+".new", []byte(next), 0600) != nil || os.Rename(path+".new", path) != nil {
				log.Print("Cannot save cursor")
				return
			}
			if since == "" {
				log.Print("Subscription ready")
			}
			since = next
		}
		time.Sleep(250 * time.Millisecond)
	}
}
