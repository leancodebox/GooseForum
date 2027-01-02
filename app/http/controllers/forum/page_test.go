package forum

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/http/views"
)

func TestPageResponsePolicies(t *testing.T) {
	r := gin.New()
	r.GET("/reset-password", ResetPassword)
	r.GET("/missing", func(c *gin.Context) { RenderNotFoundPage(c, component.MessagePageNotFound) })
	r.GET("/missing-topic", renderNotFound)

	for _, tc := range []struct {
		path                string
		status              int
		component           page.Component
		activeKey, referrer string
	}{
		{"/reset-password?token=sample", 200, page.ResetPassword, "", "no-referrer"},
		{"/missing", 404, page.Error, "", "strict-origin-when-cross-origin"},
		{"/missing-topic", 404, page.Error, "topics", "strict-origin-when-cross-origin"},
	} {
		for _, asJSON := range []bool{false, true} {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if asJSON {
				req.Header.Set("X-Goose-Page", "true")
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			h := w.Result().Header
			if w.Code != tc.status || h.Get("Cache-Control") != "no-store" || h.Get("Vary") != "X-Goose-Page, Accept" {
				t.Fatalf("%s JSON %t: status %d headers %v", tc.path, asJSON, w.Code, h)
			}
			body := w.Body.String()
			if asJSON {
				if h.Get("Referrer-Policy") != "" || h.Get("Content-Security-Policy") != "" {
					t.Fatalf("document policy on JSON: %v", h)
				}
			} else {
				if h.Get("Referrer-Policy") != tc.referrer || h.Get("X-Frame-Options") != "SAMEORIGIN" {
					t.Fatalf("%s: headers %v", tc.path, h)
				}
				_, body, _ = strings.Cut(body, `<script id="goose-payload" type="application/json">`)
				body, _, _ = strings.Cut(body, "</script>")
			}
			var payload page.Payload
			if err := json.Unmarshal([]byte(body), &payload); err != nil {
				t.Fatal(err)
			}
			if payload.Component != tc.component || payload.Version != page.Version || !strings.HasSuffix(payload.URL, tc.path) || payload.Layout.Sidebar.ActiveKey != tc.activeKey {
				t.Errorf("%s JSON %t: component %q version %q URL %q navigation %q", tc.path, asJSON, payload.Component, payload.Version, payload.URL, payload.Layout.Sidebar.ActiveKey)
			}
		}
	}
}

func TestJSONNavigationSkipsDocumentLocale(t *testing.T) {
	ensureForumTestAccessCategory(t, 994004)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.Header.Set("X-Goose-Page", "true")
	c.Request.Header.Set("Accept-Language", "en")
	renderPage(c, Page{Component: page.Login})
	if w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("expected navigation JSON, got %d", w.Code)
	}
	// RequestLang caches its first result. A JSON response should leave it unresolved.
	c.Request.Header.Set("Accept-Language", "ja")
	if lang := requestLang(c); lang != "ja" {
		t.Fatalf("document locale already resolved as %q", lang)
	}
}

func TestMain(m *testing.M) {
	if err := views.ReloadTemplates(); err != nil {
		panic(err)
	}
	m.Run()
}
