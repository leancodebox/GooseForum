package middleware

import (
	_ "embed"
	"net/http"
	"sync/atomic"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/httputil"
)

//go:embed startup.html
var startupHTML []byte

// StartupGate keeps requests on a temporary page until startup work completes.
type StartupGate struct {
	ready atomic.Int32
}

func NewStartupGate() *StartupGate {
	return &StartupGate{}
}

func (g *StartupGate) Complete() {
	g.ready.Store(1)
}

func (g *StartupGate) Handler(c fiber.Ctx) error {
	if g.ready.Load() == 1 {
		return c.Next()
	}
	httputil.SetDocumentSecurityHeaders(c)
	c.Set("Retry-After", "5")
	c.Set("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Set("Content-Type", "text/html; charset=utf-8")
	return c.Status(http.StatusServiceUnavailable).Send(startupHTML)

}
