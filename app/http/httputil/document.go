package httputil

import (
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type DocumentPolicy uint8

const (
	DocumentDefault DocumentPolicy = iota
	DocumentSensitive
	DocumentOutbound
	DocumentAgreement
)

type Document struct {
	Status   int
	Policy   DocumentPolicy
	Language string
}

// AddVary merges field names across multiple lines without narrowing Vary: *.
func AddVary(h http.Header, fields ...string) {
	var names []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		for _, existing := range names {
			if strings.EqualFold(existing, name) {
				return
			}
		}
		names = append(names, name)
	}
	for _, line := range h.Values("Vary") {
		for name := range strings.SplitSeq(line, ",") {
			add(name)
		}
	}
	for _, name := range fields {
		add(name)
	}
	for _, name := range names {
		if name == "*" {
			h.Set("Vary", "*")
			return
		}
	}
	if len(names) > 0 {
		h.Set("Vary", strings.Join(names, ", "))
	}
}

// SetPageHeaders applies to both initial HTML and page JSON.
func SetPageHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	AddVary(h, "X-Goose-Page", "Accept")
}

// SetOutboundHeaders also applies to rejected URLs and redirects.
func SetOutboundHeaders(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow")
}

func (doc Document) setHeaders(h http.Header) {
	if doc.Language != "" {
		h.Set("Content-Language", doc.Language)
	}
	if doc.Policy == DocumentOutbound {
		SetOutboundHeaders(h)
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' https: http:; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		return
	}
	SetDocumentSecurityHeaders(h)
	if doc.Policy == DocumentAgreement {
		h.Set("Cache-Control", "private, no-cache")
	} else {
		h.Set("Cache-Control", "no-store")
	}
	if doc.Policy == DocumentSensitive {
		h.Set("Referrer-Policy", "no-referrer")
	}
}

// WriteDocument applies policy before rendering, but commits the status only on success.
func WriteDocument(w http.ResponseWriter, doc Document, render func(io.Writer) error) error {
	doc.setHeaders(w.Header())
	return writeHTML(w, doc.Status, render)
}

func DocumentError(c *gin.Context, name string, err error) {
	slog.Error("render document failed", "template", name, "err", err)
	if !c.Writer.Written() {
		c.Header("Cache-Control", "no-store")
		c.String(http.StatusInternalServerError, "page unavailable")
	}
}
