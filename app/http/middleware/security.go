package middleware

import (
	"github.com/gin-gonic/gin"
)

//浏览器安全头中间件定义
func SecurityHeader(context *gin.Context) {
    context.Header("X-Frame-Options", "SAMEORIGIN")
	context.Header("X-Content-Type-Options", "nosniff")
	context.Header("Permissions-Policy", "geolocation=(),midi=(),sync-xhr=(),microphone=(),camera=(),magnetometer=(),gyroscope=(),fullscreen=(self),payment=()")
	context.Header("Referrer-Policy", "strict-origin")
	context.Next()
}