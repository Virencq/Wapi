package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxMedia = 8 << 20

type mediaRef struct{ ID, Caption, Filename string }
type upload struct {
	URI, Kind, Mime string
	Size            int
	Expires         time.Time
}

func (g *Gateway) uploadMedia(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMedia+65536)
	if r.ParseMultipartForm(maxMedia+65536) != nil || r.MultipartForm == nil || r.FormValue("messaging_product") != "whatsapp" || len(r.MultipartForm.File["file"]) != 1 {
		fail(w, 400, "Expected one multipart file")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		fail(w, 400, "Missing file")
		return
	}
	defer file.Close()
	if header.Size > maxMedia {
		fail(w, 413, "Maximum 8 MiB")
		return
	}
	prefix, err := io.ReadAll(io.LimitReader(file, 512))
	if err != nil {
		fail(w, 400, "Invalid file")
		return
	}
	mime := http.DetectContentType(prefix)
	kind := map[string]string{"image/png": "image", "image/jpeg": "image", "application/pdf": "document"}[mime]
	if kind == "" {
		fail(w, 415, "JPEG, PNG or PDF required")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(g.Server, "/")+"/_matrix/media/v3/upload", io.NewSectionReader(file, 0, header.Size))
	if err != nil {
		fail(w, 500, "Invalid server")
		return
	}
	req.ContentLength = header.Size
	req.Header.Set("Content-Type", mime)
	req.Header.Set("Authorization", "Bearer "+g.MatrixToken)
	res, err := client.Do(req)
	if err != nil {
		fail(w, 502, "Upload unavailable")
		return
	}
	defer res.Body.Close()
	var data struct {
		URI string `json:"content_uri"`
	}
	if res.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&data) != nil || !strings.HasPrefix(data.URI, "mxc://") {
		fail(w, 502, "Upload rejected")
		return
	}
	id := secret()
	g.mu.Lock()
	if g.media == nil {
		g.media = map[string]upload{}
	}
	for k, m := range g.media {
		if time.Now().After(m.Expires) {
			delete(g.media, k)
		}
	}
	g.media[id] = upload{data.URI, kind, mime, int(header.Size), time.Now().Add(time.Hour)}
	g.mu.Unlock()
	reply(w, 200, obj{"id": id})
}
func (g *Gateway) attachment(kind string, ref *mediaRef) obj {
	if ref == nil || len([]rune(ref.Caption)) > 1024 || len(ref.Filename) > 128 || strings.ContainsAny(ref.Filename, "/\\\r\n\x00") {
		return nil
	}
	g.mu.Lock()
	m, ok := g.media[ref.ID]
	g.mu.Unlock()
	if !ok || kind != m.Kind || !time.Now().Before(m.Expires) {
		return nil
	}
	name := ref.Filename
	if name == "" {
		name = map[string]string{"application/pdf": "document.pdf", "image/jpeg": "image.jpg", "image/png": "image.png"}[m.Mime]
	}
	body := ref.Caption
	if body == "" {
		body = name
	}
	typ := "m.image"
	if kind == "document" {
		typ = "m.file"
	}
	return obj{"msgtype": typ, "filename": name, "body": body, "url": m.URI, "info": obj{"mimetype": m.Mime, "size": m.Size}}
}
