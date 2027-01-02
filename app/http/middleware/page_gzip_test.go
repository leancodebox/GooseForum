package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/httputil"
)

func TestPageGzipKeepsVary(t *testing.T) {
	for _, status := range []int{200, 404, 500} {
		for _, asJSON := range []bool{false, true} {
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Header("Vary", "Origin") }, PageGzip())
			r.GET("/", func(c *gin.Context) {
				httputil.SetPageHeaders(c.Writer.Header())
				if asJSON {
					c.JSON(status, gin.H{"code": status})
					return
				}
				c.Data(status, "text/html; charset=utf-8", []byte("test"))
			})
			for _, encoding := range []string{"gzip", ""} {
				req := httptest.NewRequest(http.MethodGet, "/", nil)
				req.Header.Set("Accept-Encoding", encoding)
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				h := w.Result().Header
				if got := h.Get("Vary"); got != "Origin, Accept-Encoding, X-Goose-Page, Accept" {
					t.Errorf("status %d JSON %t: Vary = %q", status, asJSON, got)
				}
				if w.Code != status || (h.Get("Content-Encoding") == "gzip") != (status == 200 && encoding == "gzip") {
					t.Errorf("status %d JSON %t: got %d %v", status, asJSON, w.Code, h)
				}
			}
		}
	}
}

func TestPageGzipEmptyError(t *testing.T) {
	r := gin.New()
	r.Use(PageGzip())
	r.GET("/", func(c *gin.Context) {
		httputil.SetPageHeaders(c.Writer.Header())
		c.AbortWithStatus(http.StatusInternalServerError)
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	h := w.Result().Header
	if w.Code != 500 || h.Get("Content-Encoding") != "" || h.Get("Vary") != "Accept-Encoding, X-Goose-Page, Accept" {
		t.Fatalf("empty error response: %d %v", w.Code, h)
	}
}
