package middleware

import (
	"net/http"
	"net/url"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
)

// Token management accepts same-origin JSON commands, never cross-site forms.
func AgentTokenManagement(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	mediaType := webctx.MediaType(c)
	origin := c.Get("Origin")
	allowed := origin == ""
	if parsed, parseErr := url.Parse(origin); origin != "" && parseErr == nil {
		allowed = (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host == c.Get("Host") && parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == ""
		if setting.IsLocal() && origin == preferences.GetString("resource.reactDevServer") {
			allowed = true
		}
	}
	if mediaType != fiber.MIMEApplicationJSON || !allowed || c.Get("Sec-Fetch-Site") == "cross-site" {
		c.Status(http.StatusForbidden).JSON(component.FailDataCode(component.MessagePermissionDenied, nil))
		return nil
	}
	return limitAgentCommand(c)
}

var limitAgentCommand = LimitJSONBody(1 << 16)
