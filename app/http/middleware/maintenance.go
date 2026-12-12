package middleware

import (
	_ "embed"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/http/httputil"
)

//go:embed maintenance.html
var maintenanceHTML []byte

// SiteMaintenance 中间件用于检查站点是否处于维护状态
func SiteMaintenance(c *gin.Context) {
	// 从配置文件中读取维护模式状态
	maintenance := preferences.GetBool("app.maintenance")
	if maintenance {
		if strings.HasPrefix(c.Request.URL.Path, "/api/agent/") {
			if c.Request.URL.Path == "/api/agent/SKILL.md" || c.Request.URL.Path == "/api/agent/v1/openapi.json" || c.Request.URL.Path == "/api/agent/v1/API.md" || c.Request.URL.Path == "/api/agent/v1/site" {
				c.Next()
				return
			}
			id := uuid.NewString()
			c.Header("X-Request-ID", id)
			c.Header("Cache-Control", "no-store")
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "maintenance", "message": "Forum is under maintenance", "details": gin.H{}}, "requestId": id})
			return
		}
		httputil.SetDocumentSecurityHeaders(c.Writer.Header())
		// 设置HTTP状态码为503 Service Unavailable
		c.Writer.WriteHeader(http.StatusServiceUnavailable)

		// 返回优化后的维护页面
		c.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := c.Writer.Write(maintenanceHTML); err != nil {
			c.Abort()
			return
		}
		// 中止后续处理
		c.Abort()
		return
	}
	// 如果不在维护模式，则继续处理请求
	c.Next()

}
