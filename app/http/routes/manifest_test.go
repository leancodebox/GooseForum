package routes

import (
	"encoding/json"
	"fmt"
	"image/png"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

func TestPublicWebManifest(t *testing.T) {
	router := fiber.New()
	siteInfoRoute(router)
	assetRoutes(router)
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		adaptor.FiberApp(router)(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 {
			t.Fatalf("%s returned %d", path, response.Code)
		}
		return response
	}
	response := get("/manifest.webmanifest")
	if response.Header().Get("Content-Type") != "application/manifest+json" || response.Header().Get("Cache-Control") != "no-cache" {
		t.Fatal(response.Header())
	}
	var manifest struct {
		Name, ID, Scope, Display string
		StartURL                 string `json:"start_url"`
		Icons                    []struct{ Src, Sizes string }
	}
	if err := json.Unmarshal(response.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name == "" || manifest.ID != "/" || manifest.StartURL != "/" || manifest.Scope != "/" || manifest.Display != "standalone" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	required := map[string]bool{"192x192": true, "512x512": true}
	for _, icon := range manifest.Icons {
		config, err := png.DecodeConfig(get(icon.Src).Body)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%dx%d", config.Width, config.Height) != icon.Sizes {
			t.Fatalf("wrong PNG size for %s", icon.Src)
		}
		delete(required, icon.Sizes)
	}
	if len(required) != 0 {
		t.Fatalf("missing icons: %v", required)
	}
}
