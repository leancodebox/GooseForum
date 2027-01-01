package middleware

import (
	_ "embed"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/http/httputil"
)

//go:embed maintenance.html
var maintenanceHTML []byte

// SiteMaintenance 中间件用于检查站点是否处于维护状态
func SiteMaintenance(c fiber.Ctx) error {
	// 从配置文件中读取维护模式状态
	maintenance := preferences.GetBool("app.maintenance")
	if maintenance {
		if strings.HasPrefix(c.Path(), "/api/agent/") {
			if c.Path() == "/api/agent/SKILL.md" || c.Path() == "/api/agent/v1/openapi.json" || c.Path() == "/api/agent/v1/API.md" || c.Path() == "/api/agent/v1/site" {
				return c.Next()
			}
			id := uuid.NewString()
			c.Set("X-Request-ID", id)
			c.Set("Cache-Control", "no-store")
			return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{"error": fiber.Map{"code": "maintenance", "message": "Forum is under maintenance", "details": fiber.Map{}}, "requestId": id})
		}
		httputil.SetDocumentSecurityHeaders(c)
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.Status(http.StatusServiceUnavailable).Send(maintenanceHTML)
	}
	return c.Next()
}
