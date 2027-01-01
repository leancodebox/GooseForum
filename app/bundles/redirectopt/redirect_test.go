package redirectopt

import (
	"net"
	"net/url"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

func TestLocal(t *testing.T) {
	for _, unsafe := range []string{"", "https://evil.example", "//evil.example", "/\\evil.example", "javascript:alert(1)", "/path\r\nLocation: https://evil.example"} {
		if got := Local(unsafe); got != "" {
			t.Errorf("Local(%q) = %q", unsafe, got)
		}
	}
	for _, safe := range []string{"/", "/oauth2/authorize?client_id=test", "/settings?tab=binding#profile"} {
		if got := Local(safe); got != safe {
			t.Errorf("Local(%q) = %q", safe, got)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	for _, tc := range []struct {
		target, origin, proto string
		want                  bool
	}{
		{"https://example.org/oauth", "https://example.org", "", true},
		{"https://example.org/oauth", "http://example.org", "", false},
		{"http://example.org/oauth", "https://example.org", "https", true},
		{"https://example.org/oauth", "", "", false},
	} {
		target, _ := url.Parse(tc.target)
		app := fiber.New(fiber.Config{TrustProxy: true, TrustProxyConfig: fiber.TrustProxyConfig{Loopback: true}})
		c := app.AcquireCtx(new(fasthttp.RequestCtx))
		defer app.ReleaseCtx(c)
		c.RequestCtx().SetRemoteAddr(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		req := c.Request()
		req.Header.SetHost(target.Host)
		if tc.proto == "" {
			tc.proto = target.Scheme
		}
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Forwarded-Proto", tc.proto)
		if got := SameOrigin(c); got != tc.want {
			t.Errorf("SameOrigin(%s,%s,%s) = %v", tc.target, tc.origin, tc.proto, got)
		}
	}
}
