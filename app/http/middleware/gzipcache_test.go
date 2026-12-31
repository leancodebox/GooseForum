package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func assetRouter(t testing.TB) *gin.Engine {
	t.Helper()
	old := preferences.GetString("app.env", "production")
	t.Cleanup(func() { preferences.Set("app.env", old) })
	preferences.Set("app.env", "production")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CacheMiddleware, StaticGzip(), BrowserCache)
	return r
}

func BenchmarkGzipHit(b *testing.B) {
	r := assetRouter(b)
	content := bytes.Repeat([]byte("const value = 42;\n"), 4096)
	r.GET("/bench.js", func(c *gin.Context) { c.Data(http.StatusOK, "application/javascript", content) })
	req := httptest.NewRequest("GET", "/bench.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	first := httptest.NewRecorder()
	r.ServeHTTP(first, req)
	for b.Loop() {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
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
	r.GET("/test.js", func(c *gin.Context) {
		calls++
		c.Data(200, "application/javascript", []byte("hello"))
	})
	get := func(encoding, conditional string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/test.js", nil)
		req.Header.Set("Accept-Encoding", encoding)
		req.Header.Set("If-None-Match", conditional)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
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
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	w := &cachingResponseWriter{ResponseWriter: c.Writer}
	for _, data := range [][]byte{make([]byte, maxCachedAsset), {1}, {2}} {
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if !w.skip || w.body != nil || recorder.Body.Len() != maxCachedAsset+2 {
		t.Fatal("large response retained or truncated")
	}
}

func TestStaticCacheFileResponses(t *testing.T) {
	gzipCache.DeleteAll()
	t.Cleanup(gzipCache.DeleteAll)
	r := assetRouter(t)
	r.StaticFS("/assets", http.FS(fstest.MapFS{"file.js": {Data: []byte("hello world")}}))
	get := func(key, value string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/assets/file.js", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		if key != "" {
			req.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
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
