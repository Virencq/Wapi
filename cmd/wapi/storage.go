package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Only these fields are durable. Sessions, access tokens and calls never go to disk.
type accountRecord struct {
	Name, ID, Salt string
	Business       bool
	Hash           []byte
}
type thread struct {
	Read     int
	Blocked  bool
	Status   string
	Notes    string
	FollowUp string
	Pinned   bool
}
type record struct {
	Message message
	Retry   string
}
type update struct {
	version int
	changed chan struct{}
}
type workspace struct {
	db      *bolt.DB
	updates map[string]*update
	threads map[string]thread
	replies map[string][]string
	calls   map[string]callEntry
}

func (p *pilot) watch(id string) *update {
	if p.updates[id] == nil {
		p.updates[id] = &update{1, make(chan struct{})}
	}
	return p.updates[id]
}
func (p *pilot) notify(ids ...string) {
	for _, id := range ids {
		u := p.watch(id)
		u.version++
		close(u.changed)
		u.changed = make(chan struct{})
	}
}
func (p *pilot) open(path string) error {
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return err
	}
	p.db = db
	err = db.Update(func(tx *bolt.Tx) error {
		for _, name := range []string{"accounts", "messages", "files", "threads", "replies", "calls", "outbox"} {
			b, err := tx.CreateBucketIfNotExists([]byte(name))
			if err != nil {
				return err
			}
			if err = b.ForEach(func(k, v []byte) error {
				switch name {
				case "accounts":
					var a accountRecord
					if json.Unmarshal(v, &a) != nil || a.ID != string(k) || len(a.Hash) != 32 {
						return errors.New("invalid account data")
					}
					p.people[a.ID] = &person{Name: a.Name, ID: a.ID, Business: a.Business, salt: a.Salt, hash: a.Hash, token: secret()}
				case "messages":
					var r record
					if json.Unmarshal(v, &r) != nil || r.Message.ID != len(p.messages)+1 {
						return errors.New("invalid message order")
					}
					p.messages = append(p.messages, r.Message)
					if r.Retry != "" {
						p.seen[r.Retry] = r.Message.ID
					}
				case "files":
					p.used += len(v)
				case "threads":
					var t thread
					if err := json.Unmarshal(v, &t); err != nil {
						return err
					}
					p.threads[string(k)] = t
				case "calls":
					var c callEntry
					if json.Unmarshal(v, &c) != nil || c.ID != string(k) {
						return errors.New("invalid call data")
					}
					p.calls[c.ID] = c
				case "replies":
					var a []string
					if err := json.Unmarshal(v, &a); err != nil {
						return err
					}
					p.replies[string(k)] = a
				}
				return nil
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		db.Close()
		return err
	}
	return nil
}
func (p *pilot) loadWeb() error {
	if os.Getenv("WAPI_EPHEMERAL") == "1" {
		return nil
	}
	if err := os.MkdirAll("local", 0700); err != nil {
		return err
	}
	return p.open("local/web.db")
}

// A message and any accompanying file are committed together before notifying clients.
func (p *pilot) save(bucket, key string, value any, file []byte) error {
	if p.db == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return p.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte(bucket)).Put([]byte(key), data); err != nil {
			return err
		}
		if file != nil {
			if err := tx.Bucket([]byte("files")).Put([]byte(key), file); err != nil {
				return err
			}
		}
		if bucket == "messages" && p.bridge != nil {
			r, ok := value.(record)
			if !ok {
				return errors.New("invalid record")
			}
			if event := p.bridgeEvent(r.Message); event != nil {
				b, err := json.Marshal(event)
				if err != nil {
					return err
				}
				if err = tx.Bucket([]byte("outbox")).Put([]byte(key), b); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
func fileKey(i int) string { return fmt.Sprintf("%012d", i) }
func (p *pilot) file(i int) []byte {
	if p.db == nil {
		return p.files[fileKey(i)]
	}
	var b []byte
	if err := p.db.View(func(tx *bolt.Tx) error {
		b = bytes.Clone(tx.Bucket([]byte("files")).Get([]byte(fileKey(i))))
		return nil
	}); err != nil {
		return nil
	}
	return b
}
func (p *pilot) blocked(a, b string) bool {
	return p.threads[a+":"+b].Blocked || p.threads[b+":"+a].Blocked
}
func (p *pilot) post(w http.ResponseWriter, a, b, text, ext, retry string, blob []byte, replyTo int, filename string) (message, bool) {
	m := message{ID: len(p.messages) + 1, From: a, To: b, Text: text, File: ext, Time: time.Now().UTC().Format(time.RFC3339), ReplyTo: replyTo, Filename: filename}
	if err := p.save("messages", fileKey(m.ID), record{m, retry}, blob); err != nil {
		fail(w, 503, "Cannot save message")
		return message{}, false
	}
	if blob != nil {
		if p.db == nil {
			p.files[fileKey(m.ID)] = blob
		}
		p.used += len(blob)
	}
	if retry != "" {
		p.seen[retry] = m.ID
	}
	p.messages = append(p.messages, m)
	p.notify(a, b)
	p.inspect(m)
	return m, true
}
