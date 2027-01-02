package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"time"
)

type callEntry struct {
	ID, From, To, Started, Answered, Connected, Ended string
	Video                                             bool
}

var callID = regexp.MustCompile(`^[a-f0-9-]{36}$`)

func (p *pilot) handleSignal(w http.ResponseWriter, from, to string, raw []byte) bool {
	var data struct {
		ID   string `json:"id"`
		Desc struct {
			Type string `json:"type"`
			SDP  string `json:"sdp"`
		} `json:"desc"`
		Video     bool `json:"video"`
		End       bool `json:"end"`
		Connected bool `json:"connected"`
	}
	if json.Unmarshal(raw, &data) != nil || !callID.MatchString(data.ID) {
		fail(w, 400, "Invalid call")
		return false
	}
	c, exists := p.calls[data.ID]
	now := time.Now().UTC().Format(time.RFC3339)
	switch {
	case data.Desc.Type == "offer" && !exists:
		if len(data.Desc.SDP) == 0 || len(p.calls) >= 5000 {
			fail(w, 400, "Call unavailable")
			return false
		}
		c = callEntry{ID: data.ID, From: from, To: to, Started: now, Video: data.Video}
	case !exists || !((c.From == from && c.To == to) || (c.From == to && c.To == from)):
		fail(w, 403, "Unknown call")
		return false
	case c.Ended != "":
		fail(w, 409, "Call ended")
		return false
	case data.Desc.Type == "answer" && from == c.To && c.Answered == "" && len(data.Desc.SDP) > 0:
		c.Answered = now
	case data.Connected && c.Answered != "":
		if c.Connected == "" {
			c.Connected = now
		}
	case data.End:
		c.Ended = now
	default:
		fail(w, 400, "Invalid call state")
		return false
	}
	if err := p.save("calls", c.ID, c, nil); err != nil {
		fail(w, 503, "Cannot save call")
		return false
	}
	p.calls[c.ID] = c
	p.notify(c.From, c.To)
	return true
}
func (p *pilot) callList(id, peer string) []callEntry {
	list := []callEntry{}
	for _, c := range p.calls {
		if (c.From == id || c.To == id) && (peer == "" || peer == c.From || peer == c.To) {
			list = append(list, c)
		}
	}
	return list
}
func missed(c callEntry, id string) bool {
	if c.To != id || c.Answered != "" {
		return false
	}
	if c.Ended != "" {
		return true
	}
	start, e := time.Parse(time.RFC3339, c.Started)
	return e == nil && time.Since(start) > 45*time.Second
}
func fmtCalls(list []callEntry, id string) []obj {
	out := make([]obj, 0, len(list))
	for _, c := range list {
		out = append(out, obj{"id": c.ID, "from": c.From, "to": c.To, "started": c.Started, "answered": c.Answered, "connected": c.Connected, "ended": c.Ended, "video": c.Video, "missed": missed(c, id), "direction": map[bool]string{true: "outgoing", false: "incoming"}[c.From == id]})
	}
	return out
}
