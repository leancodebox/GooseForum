// Package redirectopt validates browser redirects that must remain within the
// current origin.
package redirectopt

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/gofiber/fiber/v3"
)

func Local(value string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.Contains(value, "\\") {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ""
		}
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.User != nil {
		return ""
	}
	return value
}

// SameOrigin verifies the browser origin for a request, including its scheme.
func SameOrigin(c fiber.Ctx) bool {
	origin := c.Get("Origin")
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	scheme := c.Scheme()
	return strings.EqualFold(parsed.Scheme, scheme) && strings.EqualFold(parsed.Host, c.Get("Host"))
}
