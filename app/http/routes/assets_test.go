package routes

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/resource"
)

func TestAssetsGzipSwitch(t *testing.T) {
	type manifestItem struct {
		File string   `json:"file"`
		Css  []string `json:"css"`
	}

	content, err := resource.GetTemplateFS().Open("static/dist/react/.vite/manifest.json")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			t.Skip("vite manifest is missing; run pnpm -C resource build to enable asset gzip checks")
		}
		t.Fatalf("open manifest: %v", err)
	}
	defer func() { _ = content.Close() }()

	var manifest map[string]manifestItem
	if err := json.NewDecoder(content).Decode(&manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}

	entry := manifest["index.html"]
	targets := append([]string{entry.File}, entry.Css...)
	for _, target := range targets {
		if target == "" {
			t.Fatal("manifest contains empty asset path")
		}
		assertAssetGzip(t, "/assets/react/"+strings.TrimPrefix(target, "/"), true)
		assertAssetGzip(t, "/assets/react/"+strings.TrimPrefix(target, "/"), false)
	}
}

func assertAssetGzip(t *testing.T, path string, enabled bool) {
	t.Helper()

	previous := gzipEnabled()
	preferences.Set("server.gzip", enabled)
	t.Cleanup(func() {
		preferences.Set("server.gzip", previous)
	})

	router := fiber.New()
	assetRoutes(router)

	for i := range 2 {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept-Encoding", "gzip")
		response := httptest.NewRecorder()

		adaptor.FiberApp(router)(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("%s request %d status = %d, want 200", path, i+1, response.Code)
		}
		got := response.Header().Get("Content-Encoding")
		if enabled && got != "gzip" {
			t.Fatalf("%s request %d Content-Encoding = %q, want gzip", path, i+1, got)
		}
		if !enabled && got == "gzip" {
			t.Fatalf("%s request %d Content-Encoding = gzip, want empty", path, i+1)
		}
		if response.Body.Len() == 0 {
			t.Fatalf("%s request %d body is empty", path, i+1)
		}
	}
}
