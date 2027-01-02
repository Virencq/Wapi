package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	bolt "go.etcd.io/bbolt"
)

// bridgeConfig is deliberately process-local. It is a one-business, loopback
// testing bridge. The caller must set a dedicated signing secret.
type bridgeConfig struct{ Business, Callback, Secret string }

func loadBridge() (*bridgeConfig, error) {
	id, endpoint, key := os.Getenv("WAPI_BRIDGE_BUSINESS"), os.Getenv("WAPI_BRIDGE_URL"), os.Getenv("WAPI_BRIDGE_SECRET")
	if id == "" && endpoint == "" && key == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if !digits(id) || err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || len(key) < 32 || len(key) > 256 {
		return nil, errors.New("bridge requires business ID, dedicated secret and an http://127.0.0.1:port callback without query")
	}
	return &bridgeConfig{id, endpoint, key}, nil
}

type bridgeEvent struct {
	Message message
	Sender  string
}

func (p *pilot) bridgeEvent(m message) *bridgeEvent {
	if p.bridge == nil || m.To != p.bridge.Business || m.File != "" || p.people[m.To] == nil || !p.people[m.To].Business {
		return nil
	}
	return &bridgeEvent{m, p.people[m.From].Name}
}
func (p *pilot) startBridge(ctx context.Context) {
	if p.bridge == nil || p.db == nil {
		return
	}
	go func() {
		for {
			var key, raw []byte
			err := p.db.View(func(tx *bolt.Tx) error {
				k, v := tx.Bucket([]byte("outbox")).Cursor().First()
				key = bytes.Clone(k)
				raw = bytes.Clone(v)
				return nil
			})
			if err == nil && key != nil {
				var e bridgeEvent
				if json.Unmarshal(raw, &e) == nil && p.sendBridge(ctx, e) {
					_ = p.db.Update(func(tx *bolt.Tx) error { return tx.Bucket([]byte("outbox")).Delete(key) })
					continue
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
}
func (p *pilot) sendBridge(ctx context.Context, e bridgeEvent) bool {
	m := e.Message
	if m.To != p.bridge.Business {
		return false
	}
	parsed, err := time.Parse(time.RFC3339, m.Time)
	if err != nil {
		return false
	}
	value := obj{"messaging_product": "whatsapp", "metadata": obj{"phone_number_id": m.To, "display_phone_number": m.To}, "contacts": []obj{{"wa_id": m.From, "profile": obj{"name": e.Sender}}}, "messages": []obj{{"from": m.From, "id": fmt.Sprintf("wapi.%s.%d", m.To, m.ID), "timestamp": fmt.Sprint(parsed.Unix()), "type": "text", "text": obj{"body": m.Text}}}}
	body, _ := json.Marshal(obj{"object": "whatsapp_business_account", "entry": []obj{{"id": "9" + m.To, "changes": []obj{{"field": "messages", "value": value}}}}})
	mac := hmac.New(sha256.New, []byte(p.bridge.Secret))
	mac.Write(body)
	req, err := http.NewRequestWithContext(ctx, "POST", p.bridge.Callback, bytes.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	req.Header.Set("X-Wapi-Event-ID", fmt.Sprintf("wapi.%s.%d", m.To, m.ID))
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	return res.StatusCode >= 200 && res.StatusCode < 300
}
