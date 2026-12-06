package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestEventAdmissionReleasesOnDisconnect(t *testing.T) {
	router := gin.New()
	entered := make(chan struct{})
	var limit atomic.Int64
	limit.Store(1)
	router.GET("/events", LimitSiteEventRequests(func() int { return int(limit.Load()) }), func(c *gin.Context) {
		if c.Query("wait") != "" {
			close(entered)
			<-c.Request.Context().Done()
		}
		c.Status(http.StatusNoContent)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/events?wait=1", nil))
	}()
	<-entered
	call := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/events"+query, nil))
		return rec
	}
	if rec := call(""); rec.Code != 503 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("over capacity: %d", rec.Code)
	}
	limit.Store(2)
	if rec := call(""); rec.Code != 204 {
		t.Fatalf("after raising limit: %d", rec.Code)
	}
	limit.Store(1)
	if rec := call(""); rec.Code != 503 {
		t.Fatalf("after lowering limit: %d", rec.Code)
	}
	cancel()
	<-done
	if rec := call("?" + strings.Repeat("x", 1025)); rec.Code != 414 {
		t.Fatalf("oversized query: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	req.Header.Set("Cookie", strings.Repeat("a", 32<<10))
	headers := httptest.NewRecorder()
	router.ServeHTTP(headers, req)
	if headers.Code != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("oversized headers: %d", headers.Code)
	}
	if rec := call(""); rec.Code != 204 {
		t.Fatalf("after disconnect: %d", rec.Code)
	}
}
