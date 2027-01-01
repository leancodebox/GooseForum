package forum

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
)

func TestHomePageRequestReturnsPayload(t *testing.T) {
	ensureForumTestAccessCategory(t, 994001)

	router := fiber.New()
	router.Get("/", Home)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Goose-Page", "true")
	req.Header.Set("Accept", "text/html")
	recorder := httptest.NewRecorder()

	adaptor.FiberApp(router)(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Result().Header.Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
	}
	var payload PagePayload
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload.Layout.Site.ImageUploadMode != string(filestorage.ImageUploadMode()) {
		t.Fatalf("unexpected page upload mode %q: %v", payload.Layout.Site.ImageUploadMode, err)
	}
	for _, key := range []string{"X-Frame-Options", "Referrer-Policy", "Content-Security-Policy"} {
		if recorder.Result().Header.Get(key) != "" {
			t.Errorf("unexpected %s on JSON payload", key)
		}
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("expected page payload response to avoid browser cache, got %q", got)
	}
}

func TestHomeHTMLReturnsNoJSContent(t *testing.T) {
	ensureForumTestAccessCategory(t, 994002)

	router := fiber.New()
	router.Get("/", Home)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	adaptor.FiberApp(router)(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Result().Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
	}
	if got := recorder.Result().Header.Get("Content-Security-Policy"); got != "base-uri 'none'; object-src 'none'; frame-ancestors 'self'" {
		t.Errorf("unexpected document policy %q", got)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `id="goose-app"`) {
		t.Fatalf("expected app mount point in HTML: %s", body)
	}
	if !strings.Contains(body, `id="goose-payload"`) {
		t.Fatalf("expected initial payload in HTML: %s", body)
	}
	if !strings.Contains(body, `<noscript>`) {
		t.Fatalf("expected noscript fallback in HTML: %s", body)
	}
	if strings.Contains(body, `goose-seo-content`) {
		t.Fatalf("expected no hidden SEO duplicate in HTML: %s", body)
	}
}

func TestHomeGzipResponseDeclaresHTMLContentType(t *testing.T) {
	ensureForumTestAccessCategory(t, 994003)

	router := fiber.New()
	router.Use(compress.New())
	router.Get("/", Home)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	adaptor.FiberApp(router)(recorder, req)
	response := recorder.Result()
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}
	if got := response.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := response.Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html; charset=utf-8", got)
	}
}

func TestRenderMissingPageTemplateReturnsPlainTextError(t *testing.T) {
	router := fiber.New()
	router.Get("/", func(c fiber.Ctx) {
		renderPage(c, "missing.gohtml", PagePayload{})
	})
	recorder := httptest.NewRecorder()
	adaptor.FiberApp(router)(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	response := recorder.Result()
	defer response.Body.Close()

	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusInternalServerError)
	}
	if got := response.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/plain; charset=utf-8", got)
	}
}

func TestHomeSidebarActiveKeyMatchesSelectedSort(t *testing.T) {
	for _, test := range []struct{ sort, key string }{
		{"latest", "topics"}, {"hot", "hot"}, {"popular", "popular"}, {"unknown", "topics"},
	} {
		if got := activeKeyForHome(test.sort); got != test.key {
			t.Errorf("sort %q: expected sidebar key %q, got %q", test.sort, test.key, got)
		}
	}
}

func TestReactResourceEntryIncludesRefreshPreamble(t *testing.T) {
	html := string(resourceEntry("src/site/entry.tsx"))
	if setting.IsProduction() {
		if !strings.Contains(html, "/assets/react/") || strings.Contains(html, "@vite/client") {
			t.Fatalf("invalid React production entry: %s", html)
		}
		return
	}
	if !strings.Contains(html, "__vite_plugin_react_preamble_installed__") || !strings.Contains(html, "/src/main.tsx") {
		t.Fatalf("missing React development entry: %s", html)
	}
}

func TestReactProductionManifestEntry(t *testing.T) {
	entries := map[string]manifestItem{
		"index.html":          {File: "assets/site.js", Imports: []string{"shared"}},
		"src/site/entry.tsx":  {File: "assets/forum.js"},
		"src/admin/entry.tsx": {File: "assets/admin.js"},
		"shared":              {Css: []string{"assets/app.css"}},
	}
	html := string(manifestEntry(entries, "index.html", "src/site/entry.tsx", "react/"))
	for _, path := range []string{"/assets/react/assets/site.js", "/assets/react/assets/app.css"} {
		if !strings.Contains(html, path) {
			t.Fatalf("missing production resource %s: %s", path, html)
		}
	}
	if !strings.Contains(html, `rel="modulepreload" href="`+resourceAsset("react/assets/forum.js")+`"`) || strings.Contains(html, "assets/admin.js") {
		t.Fatalf("expected only the current layout to be preloaded: %s", html)
	}
	if strings.Contains(html, "@vite") {
		t.Fatal("production entry contains Vite development script")
	}
}

func TestResourceAssetUsesConfiguredCDN(t *testing.T) {
	old := preferences.GetString("app.cdn_url", "")
	preferences.Set("app.cdn_url", "https://cdn.example.com/forum/")
	t.Cleanup(func() { preferences.Set("app.cdn_url", old) })

	if got := resourceAsset("react/assets/site.js"); got != "https://cdn.example.com/forum/assets/react/assets/site.js" {
		t.Fatalf("resource asset = %q", got)
	}
}
