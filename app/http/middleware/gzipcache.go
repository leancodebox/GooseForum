package middleware

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/valyala/fasthttp"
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

func Gzip(c fiber.Ctx) error {
	if err := c.Next(); err != nil {
		return err
	}
	r := c.Response()
	if c.Method() == http.MethodHead || c.Get("Range") != "" || len(r.Header.ContentEncoding()) != 0 || (!r.IsBodyStream() && len(r.Body()) == 0) {
		return nil
	}
	c.Vary("Accept-Encoding")
	if !c.Request().Header.HasAcceptEncoding("gzip") {
		return nil
	}
	// Body() turns stream read failures into error text. Never publish
	// that text as a successful, cacheable asset.
	var body []byte
	if r.IsBodyStream() {
		buf := fasthttp.AcquireResponse()
		defer fasthttp.ReleaseResponse(buf)
		if err := r.BodyWriteTo(buf.BodyWriter()); err != nil {
			r.Header.Del("Content-Length")
			c.Set("Cache-Control", "no-store")
			return fiber.ErrInternalServerError
		}
		body = buf.Body()
	} else {
		body = r.Body()
	}
	r.SetBodyRaw(fasthttp.AppendGzipBytes(nil, body))
	r.Header.Del("Content-Length")
	c.Set("Content-Encoding", "gzip")
	return nil
}

func CacheMiddleware(c fiber.Ctx) error {
	if !setting.IsProduction() || c.Method() != http.MethodGet || !c.Request().Header.HasAcceptEncoding("gzip") {
		return c.Next()
	}
	for _, k := range []string{"Range", "ETag", "If-Range", "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "Upgrade"} {
		if c.Get(k) != "" {
			return c.Next()
		}
	}
	key := c.Path()
	if item := gzipCache.Get(key); item != nil {
		cached := item.Value()
		for name, values := range cached.headers {
			c.Set(name, values[0])
		}
		return c.Send(cached.body)
	}
	if err := c.Next(); err != nil {
		return err
	}
	r := c.Response()
	if !r.IsBodyStream() && r.StatusCode() == 200 && c.GetRespHeader("Content-Encoding") == "gzip" && len(r.Body()) <= maxCachedAsset {
		headers := http.Header{}
		for _, name := range []string{"Content-Type", "Content-Encoding", "Cache-Control", "Last-Modified", "Vary", "Accept-Ranges", "ETag"} {
			if value := c.GetRespHeader(name); value != "" {
				headers.Set(name, strings.Clone(value))
			}
		}
		gzipCache.Set(strings.Clone(key), cachedResponse{headers: headers, body: bytes.Clone(r.Body())}, ttlcache.NoTTL)
	}
	return nil
}
