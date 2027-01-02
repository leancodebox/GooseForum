package middleware

import (
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/httputil"
)

// gin-contrib/gzip removes the entire Vary header when it bypasses
// compression for errors. Keep the page's negotiated fields until the write.
type pageGzipWriter struct {
	gin.ResponseWriter
	vary []string
}

func (w *pageGzipWriter) WriteHeader(status int) {
	if status >= 400 {
		w.vary = w.Header().Values("Vary")
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *pageGzipWriter) restoreVary() {
	if len(w.vary) > 0 && w.Header().Get("Vary") == "" {
		w.Header()["Vary"] = w.vary
	}
}

func (w *pageGzipWriter) WriteHeaderNow() {
	// AbortWithStatus commits an empty response before gzip's cleanup.
	if w.Status() >= 400 {
		w.Header().Del("Content-Encoding")
	}
	w.ResponseWriter.WriteHeaderNow()
}

func (w *pageGzipWriter) Write(p []byte) (int, error) {
	w.restoreVary()
	return w.ResponseWriter.Write(p)
}

func PageGzip() gin.HandlerFunc {
	compress := gzip.Gzip(gzip.DefaultCompression)
	return func(c *gin.Context) {
		original := c.Writer
		writer := &pageGzipWriter{ResponseWriter: original}
		c.Writer = writer
		defer func() {
			c.Writer = original
			// The gzip middleware also clears Vary in its deferred cleanup.
			writer.restoreVary()
		}()
		compress(c)
		// When compression is skipped, gzip leaves the writer untouched
		// and Gin runs the remaining handlers after this middleware returns.
		if c.Writer == writer && !writer.Written() {
			httputil.AddVary(writer.Header(), "Accept-Encoding")
		}
	}
}
