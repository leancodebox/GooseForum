package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
)

// Only immutable, embedded static files use this cache. Charge backing arrays
// and reserve space for headers so that even tiny responses have a cost.
const maxCachedAsset = 1 << 20

var gzipCache = ttlcache.New(ttlcache.WithMaxCost(16<<20, func(item ttlcache.CostItem[string, cachedResponse]) uint64 {
	return uint64(cap(item.Value.body) + len(item.Key) + 1024)
}))

type cachedResponse struct {
	headers http.Header
	body    []byte
}

type cachingResponseWriter struct {
	gin.ResponseWriter
	body []byte
	skip bool
}

func (w *cachingResponseWriter) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	if !w.skip {
		if err != nil || n != len(data) || len(w.body)+n > maxCachedAsset {
			w.skip = true
			w.body = nil
		} else {
			w.body = append(w.body, data...)
		}
	}
	return n, err
}

// StaticGzip preserves the file server's byte offsets for partial responses.
func StaticGzip() gin.HandlerFunc {
	compress := gzip.Gzip(gzip.DefaultCompression)
	return func(c *gin.Context) {
		if c.GetHeader("Range") == "" {
			compress(c)
		}
	}
}

func CacheMiddleware(c *gin.Context) {
	r := c.Request
	if !setting.IsProduction() || r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return
	}
	// Let the file server handle conditional and partial requests. gin-contrib
	// also reflects request ETags, which must never enter the shared cache.
	for _, key := range []string{"Range", "ETag", "If-Range", "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "Upgrade"} {
		if r.Header.Get(key) != "" {
			return
		}
	}
	key := r.URL.Path
	if item := gzipCache.Get(key); item != nil {
		cached := item.Value()
		for k, values := range cached.headers {
			c.Writer.Header()[k] = append([]string(nil), values...)
		}
		c.Data(http.StatusOK, cached.headers.Get("Content-Type"), cached.body)
		c.Abort()
		return
	}

	writer := &cachingResponseWriter{ResponseWriter: c.Writer}
	c.Writer = writer
	c.Next()
	if !writer.skip && writer.Status() == http.StatusOK && writer.Size() == len(writer.body) && writer.Header().Get("Content-Encoding") == "gzip" {
		gzipCache.Set(strings.Clone(key), cachedResponse{headers: writer.Header().Clone(), body: writer.body}, ttlcache.NoTTL)
	}
}
