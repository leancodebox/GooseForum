package console

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func TestSecurityHeadersOnSiteResponses(t *testing.T) {
	maintenance := preferences.GetBool("app.maintenance")
	preferences.Set("app.maintenance", false)
	t.Cleanup(func() { preferences.Set("app.maintenance", maintenance) })
	runtime, err := newServeRuntime("0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.listener.Close() })

	check := func(t *testing.T, path string, wantStatus int, document bool) {
		t.Helper()
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", "text/html")
		runtime.server.Handler.ServeHTTP(recorder, req)
		response := recorder.Result()
		defer response.Body.Close()
		if response.StatusCode != wantStatus {
			t.Fatalf("status = %d, want %d", response.StatusCode, wantStatus)
		}
		if got := response.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q", got)
		}
		for header, want := range map[string]string{
			"X-Frame-Options":         "SAMEORIGIN",
			"Content-Security-Policy": "base-uri 'none'; object-src 'none'; frame-ancestors 'self'",
			"Referrer-Policy":         "strict-origin-when-cross-origin",
		} {
			if !document {
				want = ""
			}
			if got := response.Header.Get(header); got != want {
				t.Errorf("%s = %q, want %q", header, got, want)
			}
		}
	}

	t.Run("starting", func(t *testing.T) { check(t, "/robots.txt", http.StatusServiceUnavailable, true) })
	runtime.startupGate.Complete()
	t.Run("ready", func(t *testing.T) { check(t, "/robots.txt", http.StatusOK, false) })
	t.Run("stylesheet", func(t *testing.T) { check(t, "/static/css/agreement.css", http.StatusOK, false) })
	preferences.Set("app.maintenance", true)
	t.Run("maintenance", func(t *testing.T) { check(t, "/robots.txt", http.StatusServiceUnavailable, true) })
}

func TestVisitorIP(t *testing.T) {
	engine, err := newGinEngine()
	if err != nil {
		t.Fatal(err)
	}
	engine.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	for _, tc := range []struct {
		name, peer, realIP, forwardedFor, want string
	}{
		{"direct", "192.0.2.1:1234", "", "", "192.0.2.1"},
		{"direct with forwarding headers", "192.0.2.1:1234", "198.51.100.8", "203.0.113.9", "192.0.2.1"},
		{"container gateway", "172.17.0.1:1234", "198.51.100.8", "", "172.17.0.1"},
		{"local proxy", "127.0.0.1:1234", "198.51.100.8", "203.0.113.9", "198.51.100.8"},
		{"IPv6 local proxy", "[::1]:1234", "2001:db8::8", "", "2001:db8::8"},
		{"missing real IP", "127.0.0.1:1234", "", "203.0.113.9", "127.0.0.1"},
		{"invalid real IP", "127.0.0.1:1234", "unknown", "", "127.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/ip", nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Real-IP", tc.realIP)
			req.Header.Set("X-Forwarded-For", tc.forwardedFor)
			r := httptest.NewRecorder()
			engine.ServeHTTP(r, req)
			if got := r.Body.String(); got != tc.want {
				t.Fatalf("client IP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShutdownSignalsPollsBeforeDrainingHTTP(t *testing.T) {
	rt, err := newServeRuntime("0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.server.Close() })
	waiting := make(chan struct{})
	rt.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(waiting)
		select {
		case <-rt.stopEventPolls:
			w.WriteHeader(http.StatusServiceUnavailable)
		case <-r.Context().Done():
		}
	})
	served := make(chan error, 1)
	go func() { served <- rt.server.Serve(rt.listener) }()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+rt.listener.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	status := make(chan int, 1)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			status <- 0
			return
		}
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
		status <- res.StatusCode
	}()
	select {
	case <-waiting:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not enter handler")
	}
	rt.quit <- os.Interrupt
	drained := make(chan struct{})
	go func() {
		if err := rt.wait(); err != nil {
			t.Error(err)
		}
		close(drained)
	}()
	select {
	case <-drained:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not drain the waiting handler")
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("Serve returned %v", err)
	}
	if got := <-status; got != http.StatusServiceUnavailable {
		t.Fatalf("waiting handler status: %d", got)
	}
}

func TestShadowAfterShutdownDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !waitForShadow(ctx, nil) {
		t.Fatal("no workers should not trigger a timeout")
	}
	done := make(chan struct{})
	if waitForShadow(ctx, done) {
		t.Fatal("running workers should trigger a timeout")
	}
	close(done)
	if !waitForShadow(ctx, done) {
		t.Fatal("finished workers should not trigger a timeout")
	}
}

func TestServeReportsOccupiedPort(t *testing.T) {
	previousEnv := preferences.GetString("app.env")
	preferences.Set("app.env", "local")
	defer preferences.Set("app.env", previousEnv)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	previous := preferences.GetString("server.port")
	preferences.Set("server.port", port)
	defer preferences.Set("server.port", previous)
	err = CmdServe.RunE(CmdServe, nil)
	if err == nil || !strings.Contains(err.Error(), "端口 "+port+" 已被占用") {
		t.Fatalf("unexpected startup error: %v", err)
	}
}

func TestStartupFailureSurvivesShutdown(t *testing.T) {
	rt, err := newServeRuntime("0")
	if err != nil {
		t.Fatal(err)
	}
	defer rt.listener.Close()
	first := errors.New("startup failed")
	rt.fail(first)
	rt.fail(errors.New("secondary"))
	if err := rt.wait(); !errors.Is(err, first) {
		t.Fatalf("shutdown error = %v", err)
	}
}
