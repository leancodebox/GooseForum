package oneboxservice

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

type previewTransport func(*http.Request) (*http.Response, error)

func (f previewTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProviderFallbacks(t *testing.T) {
	resetBudget(t)
	if err := dbconnect.Connect().AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	original := hotdataserve.GetPostingSettingsConfigCache()
	cfg := original
	cfg.Onebox = testPolicy().OneboxSettings
	if err := pageConfig.SavePostingConfig(cfg, nil); err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearPostingSettingsConfigCache()
	defer func() { pageConfig.SavePostingConfig(original, nil); hotdataserve.ClearPostingSettingsConfigCache() }()
	old := client.Transport
	defer func() { client.Transport = old }()
	hits := map[string]int{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client.Transport = previewTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "go.dev" || req.Referer() != "" {
			t.Errorf("unexpected request %s", req.URL)
		}
		hits[req.URL.Path]++
		status, ct, body := 200, "text/html", ""
		h := http.Header{}
		switch req.URL.Path {
		case "/cancel":
			cancel()
			body = "<head><title>First</title></head>"
		case "/a":
			status = 302
			h.Set("Location", "/b")
		case "/b":
			body = `<head><meta name="twitter:title" content="Twitter title"><link rel="alternate" type="application/json+oembed" href="/embed?format=json"></head>`
		case "/embed":
			ct = "application/json"
			body = `{"author_name":"Test author","html":"<script>bad</script>"}`
		case "/denied":
			status = 403
		case "/loop":
			status = 301
			h.Set("Location", "/loop")
		case "/blocked":
			status = 302
			h.Set("Location", "https://127.0.0.1/")
		default:
			t.Errorf("unexpected path %s", req.URL)
		}
		h.Set("Content-Type", ct)
		return &http.Response{Request: req, StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	_ = failures.Clear(t.Context())
	_ = drafts.Clear(t.Context())
	preview := func(path string) string {
		return Preview(t.Context(), 8821, markdown2html.PostMarkdownToHTML("https://go.dev/"+path), true, "en", 0)
	}
	card := preview("a")
	if !strings.Contains(card, "Twitter title") || !strings.Contains(card, "Test author") || strings.Contains(card, "<script") {
		t.Fatal(card)
	}
	for range 2 {
		if got := preview("denied"); !strings.Contains(got, "denied access") {
			t.Fatal(got)
		}
	}
	if hits["/denied"] != 1 {
		t.Fatal(hits)
	}
	for _, path := range []string{"loop", "blocked"} {
		if got := preview(path); !strings.Contains(got, "security policy") {
			t.Fatal(got)
		}
	}
	if hits["/loop"] != 4 {
		t.Fatal(hits)
	}
	Preview(ctx, 8821, markdown2html.PostMarkdownToHTML("https://go.dev/cancel\nhttps://go.dev/skipped"), true, "en", 0)
	if hits["/cancel"] != 1 || hits["/skipped"] != 0 {
		t.Fatal(hits)
	}
}
