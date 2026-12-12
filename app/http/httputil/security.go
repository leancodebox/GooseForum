package httputil

import "net/http"

// SetDocumentSecurityHeaders applies the HTML defaults before the first write.
// Leave resource origins unrestricted for custom themes, plugins and CDNs.
func SetDocumentSecurityHeaders(h http.Header) {
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("Content-Security-Policy", "base-uri 'none'; object-src 'none'; frame-ancestors 'self'")
}
