package redirectopt

import (
	"net/http/httptest"
	"testing"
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
		req := httptest.NewRequest("POST", tc.target, nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Forwarded-Proto", tc.proto)
		if got := SameOrigin(req); got != tc.want {
			t.Errorf("SameOrigin(%s,%s,%s) = %v", tc.target, tc.origin, tc.proto, got)
		}
	}
}
