package forum

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

func TestPublicAgreementPages(t *testing.T) {
	router := fiber.New()
	router.Get("/terms", Agreement)
	router.Get("/privacy", Agreement)
	for _, tc := range []struct{ path, lang, title string }{{"/terms", "en", "Terms of service"}, {"/privacy", "ja", "プライバシーポリシー"}} {
		response := httptest.NewRecorder()
		adaptor.FiberApp(router)(response, httptest.NewRequest(http.MethodGet, tc.path+"?lang="+tc.lang, nil))
		body := response.Body.String()
		if strings.Contains(body, "goose-payload") || strings.Contains(body, "<script") || !strings.Contains(body, "/static/css/agreement.css") {
			t.Fatalf("%s should render a standalone reading page", tc.path)
		}
		if response.Code != http.StatusOK || response.Header().Get("Content-Language") != tc.lang || !strings.Contains(response.Body.String(), "<h1>"+tc.title+"</h1>") {
			t.Fatalf("%s: %s", tc.path, response.Body)
		}
	}
}

func TestAgreementBrand(t *testing.T) {
	for _, tc := range []struct{ mode, text, image, theme, want string }{
		{"text", "Example Community", "", "gf-light", "Example Community"},
		{"text", "", "", "gf-light", "Test Forum"},
		{"image", "", "/brand/logo.svg", "gf-light", `src="/brand/logo.svg"`},
		{"default", "", "", "gf-light", "/static/brand/gooseforum-light.svg"},
		{"image", "", "", "gf-dark", "/static/brand/gooseforum-dark.svg"},
	} {
		response := httptest.NewRecorder()
		data := map[string]any{"Site": "Test Forum", "BrandType": tc.mode, "BrandText": tc.text, "BrandImage": tc.image, "Theme": ThemePayload{Current: tc.theme}, "Body": "", "Title": "Policy"}
		if err := currentRegistry.Load().render(response, "agreement.gohtml", data); err != nil {
			t.Fatal(err)
		}
		_, brand, ok := strings.Cut(response.Body.String(), `aria-label="Test Forum">`)
		brand, _, _ = strings.Cut(brand, "</a>")
		if !ok || !strings.Contains(brand, tc.want) {
			t.Fatalf("brand for %s/%s: %s", tc.mode, tc.theme, brand)
		}
	}
}
