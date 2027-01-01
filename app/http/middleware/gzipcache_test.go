package middleware

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"testing/iotest"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func assetRouter(t testing.TB) *fiber.App {
	t.Helper()
	old := preferences.GetString("app.env", "production")
	t.Cleanup(func() { preferences.Set("app.env", old) })
	preferences.Set("app.env", "production")

	r := fiber.New()
	r.Use(CacheMiddleware, Gzip, BrowserCache)
	return r
}

func BenchmarkGzipHit(b *testing.B) {
	r := assetRouter(b)
	content := bytes.Repeat([]byte("const value = 42;\n"), 4096)
	r.Get("/bench.js", func(c fiber.Ctx) {
		c.Set("Content-Type", "application/javascript")
		c.Status(http.StatusOK).Send(content)
	})
	req := httptest.NewRequest("GET", "/bench.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	first := httptest.NewRecorder()
	adaptor.FiberApp(r)(first, req)
	for b.Loop() {
		w := httptest.NewRecorder()
		adaptor.FiberApp(r)(w, req)
		if w.Code != 200 || !bytes.Equal(first.Body.Bytes(), w.Body.Bytes()) {
			b.Fatal("cached response changed")
		}
	}
}

func TestStaticCacheVariants(t *testing.T) {
	gzipCache.DeleteAll()
	t.Cleanup(gzipCache.DeleteAll)
	r := assetRouter(t)
	calls := 0
	r.Get("/test.js", func(c fiber.Ctx) {
		calls++
		c.Set("Content-Type", "application/javascript")
		c.Status(200).Send([]byte("hello"))
	})
	get := func(encoding, conditional string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/test.js", nil)
		req.Header.Set("Accept-Encoding", encoding)
		req.Header.Set("If-None-Match", conditional)
		w := httptest.NewRecorder()
		adaptor.FiberApp(r)(w, req)
		return w
	}
	first, hit := get("gzip", ""), get("gzip", "")
	if calls != 1 || hit.Header().Get("Content-Encoding") != "gzip" || !bytes.Equal(first.Body.Bytes(), hit.Body.Bytes()) {
		t.Fatal("invalid gzip hit", calls)
	}
	if got := get("", ""); got.Body.String() != "hello" || got.Header().Get("Content-Encoding") != "" {
		t.Fatal("plain response changed")
	}
	get("gzip", "*")
	if calls != 3 {
		t.Fatal("conditional request served from cache")
	}
}

func TestStaticCacheStopsCapturingOversizedBody(t *testing.T) {
	r := assetRouter(t)
	data := make([]byte, maxCachedAsset+4096)
	rand.Read(data)
	r.Get("/large", func(c fiber.Ctx) error { return c.Send(data) })
	req := httptest.NewRequest("GET", "/large", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	adaptor.FiberApp(r)(w, req)
	reader, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, data) || gzipCache.Get("/large") != nil {
		t.Fatal("large response retained or truncated")
	}
}

func TestStaticCacheFileResponses(t *testing.T) {
	gzipCache.DeleteAll()
	t.Cleanup(gzipCache.DeleteAll)
	r := assetRouter(t)
	r.Get("/assets/*", static.New("", static.Config{FS: fstest.MapFS{"file.js": {Data: []byte("hello world")}}, ByteRange: true}))
	get := func(key, value string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/assets/file.js", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		if key != "" {
			req.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		adaptor.FiberApp(r)(w, req)
		return w
	}
	get("ETag", `"request-only"`)
	full := get("", "")
	if full.Code != http.StatusOK || full.Header().Get("ETag") != "" || full.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("unexpected cached headers: %d %v", full.Code, full.Header())
	}
	part := get("Range", "bytes=1-3")
	if part.Code != http.StatusPartialContent || part.Header().Get("Content-Encoding") != "" || part.Body.String() != "ell" {
		t.Errorf("unexpected byte range: %d %v %q", part.Code, part.Header(), part.Body.String())
	}
}

func TestStaticGzipStreamFailure(t *testing.T) {
	r := assetRouter(t)
	const path = "/broken.js"
	t.Cleanup(func() { gzipCache.Delete(path) })
	r.Get(path, func(c fiber.Ctx) error {
		return c.SendStream(iotest.ErrReader(io.ErrUnexpectedEOF))
	})
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := r.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 500 || gzipCache.Get(path) != nil || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("stream error: status %d, cached %v, headers %v", res.StatusCode, gzipCache.Get(path) != nil, res.Header)
	}
}
