package views

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/http/page"
)

func TestAgreementBrand(t *testing.T) {
	for _, tc := range []struct{ mode, text, image, theme, want string }{
		{"text", "Example Community", "", "gf-light", "Example Community"},
		{"text", "", "", "gf-light", "Test Forum"},
		{"image", "", "/brand/logo.svg", "gf-light", `src="/brand/logo.svg"`},
		{"default", "", "", "gf-light", "/static/brand/gooseforum-light.svg"},
		{"image", "", "", "gf-dark", "/static/brand/gooseforum-dark.svg"},
	} {
		response := httptest.NewRecorder()
		data := map[string]any{"Site": "Test Forum", "BrandType": tc.mode, "BrandText": tc.text, "BrandImage": tc.image, "Theme": page.ThemePayload{Current: tc.theme}, "Body": "", "Title": "Policy"}
		if err := pages.Current().Execute(response, "agreement.gohtml", data); err != nil {
			t.Fatal(err)
		}
		_, brand, ok := strings.Cut(response.Body.String(), `aria-label="Test Forum">`)
		brand, _, _ = strings.Cut(brand, "</a>")
		if !ok || !strings.Contains(brand, tc.want) {
			t.Fatalf("brand for %s/%s: %s", tc.mode, tc.theme, brand)
		}
	}
}
