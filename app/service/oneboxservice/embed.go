package oneboxservice

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"
)

// Use discovered JSON only for missing metadata; provider HTML is never embedded.
func (m *pageMetadata) complete(ctx context.Context, page *url.URL) {
	if m.embed == "" || len(m.embed) > 2048 || m.title != "" && m.cover != "" && m.description != "" {
		return
	}
	endpoint, err := page.Parse(m.embed)
	if err != nil {
		return
	}
	query, err := url.ParseQuery(endpoint.RawQuery)
	if err != nil {
		return
	}
	// oEmbed discovery often carries the public page URL and format in the query.
	for k, vs := range query {
		if len(vs) != 1 {
			return
		}
		switch k {
		case "url":
			if vs[0] != page.String() {
				return
			}
		case "format":
			if vs[0] != "json" {
				return
			}
		default:
			return
		}
	}
	endpoint.RawQuery = ""
	target := settings().target(endpoint.String())
	if target == nil {
		return
	}
	target.RawQuery = query.Encode()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "GooseForum-Onebox/1.0")
	req.Header.Set("Accept", "application/json, application/json+oembed")
	res, err := client.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != 200 || media != "application/json" && media != "application/json+oembed" {
		return
	}
	var obj struct {
		Title     string `json:"title"`
		Author    string `json:"author_name"`
		Thumbnail string `json:"thumbnail_url"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(data) > 65536 || json.Unmarshal(data, &obj) != nil {
		return
	}
	if m.title == "" {
		m.title = clean(obj.Title, 160)
	}
	if m.description == "" {
		m.description = clean(obj.Author, 320)
	}
	if m.cover == "" {
		m.cover = obj.Thumbnail
	}
}
