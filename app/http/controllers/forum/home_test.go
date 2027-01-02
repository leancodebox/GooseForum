package forum

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
)

func TestHomePageRequestReturnsPayload(t *testing.T) {
	ensureForumTestAccessCategory(t, 994001)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", Home)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Goose-Page", "true")
	req.Header.Set("Accept", "text/html")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Result().Header.Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
	}
	var payload page.Payload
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
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", Home)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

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
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(gzip.Gzip(gzip.DefaultCompression))
	router.GET("/", Home)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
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

func TestUnknownPageComponentFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", func(c *gin.Context) {
		renderPage(c, Page{Component: "unknown"})
		if _, ok := c.Get(accessSnapshotContextKey); ok {
			t.Error("unknown component resolved layout permissions")
		}
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	response := recorder.Result()
	defer response.Body.Close()

	if response.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusInternalServerError)
	}
	if recorder.Body.Len() != 0 {
		t.Fatal("unknown component fell back to a page")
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

func TestRenderFailureDiscardsPartialHTML(t *testing.T) {
	for _, tc := range []struct {
		name      string
		component page.Component
		props     any
	}{
		{"json", page.Login, make(chan int)},
		{"missing field", page.Home, struct{}{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/", func(c *gin.Context) {
				renderPage(c, Page{Status: http.StatusNotFound, Component: tc.component, Props: tc.props, Meta: page.Meta{Title: "partial title"}})
			})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
			if w.Code != http.StatusInternalServerError || w.Body.String() != "page unavailable" || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Fatalf("expected a plain 500 without partial HTML or internal errors, got %d %q", w.Code, w.Body.String())
			}
		})
	}
}
