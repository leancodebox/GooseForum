package forum

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPublicAgreementPages(t *testing.T) {
	router := gin.New()
	router.GET("/terms", Agreement)
	router.GET("/privacy", Agreement)
	for _, tc := range []struct{ path, lang, title string }{{"/terms", "en", "Terms of service"}, {"/privacy", "ja", "プライバシーポリシー"}} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path+"?lang="+tc.lang, nil))
		body := response.Body.String()
		if strings.Contains(body, "goose-payload") || strings.Contains(body, "<script") || !strings.Contains(body, "/static/css/agreement.css") {
			t.Fatalf("%s should render a standalone reading page", tc.path)
		}
		if response.Header().Get("Cache-Control") != "private, no-cache" {
			t.Errorf("unexpected agreement cache policy %q", response.Header().Get("Cache-Control"))
		}
		if response.Code != http.StatusOK || response.Header().Get("Content-Language") != tc.lang || !strings.Contains(response.Body.String(), "<h1>"+tc.title+"</h1>") {
			t.Fatalf("%s: %s", tc.path, response.Body)
		}
	}
}
