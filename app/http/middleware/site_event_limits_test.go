package middleware

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

func TestEventAdmissionReleasesOnDisconnect(t *testing.T) {
	router := fiber.New()
	entered := make(chan struct{})
	var limit atomic.Int64
	limit.Store(1)
	router.Get("/events", LimitSiteEventRequests(func() int { return int(limit.Load()) }), func(c fiber.Ctx) {
		if c.Query("wait") != "" {
			close(entered)
			select {
			case <-c.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}
		c.Status(http.StatusNoContent)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go router.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true})
	t.Cleanup(func() { router.ShutdownWithTimeout(time.Second) })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+ln.Addr().String()+"/events?wait=1", nil)
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("poll never started")
	}
	call := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		adaptor.FiberApp(router)(rec, httptest.NewRequest(http.MethodGet, "/events"+query, nil))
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
	adaptor.FiberApp(router)(headers, req)
	if headers.Code != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("oversized headers: %d", headers.Code)
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		deadline := time.Now().Add(3 * time.Second)
		for call("").Code != 204 {
			if time.Now().After(deadline) {
				t.Fatal("poll still active after disconnect")
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
}
