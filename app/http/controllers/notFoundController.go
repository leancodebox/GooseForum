package controllers

import (
	"net/http"
	"strings"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
	"github.com/leancodebox/GooseForum/app/http/httputil"

	"github.com/gin-gonic/gin"
)

const (
	contentTypeHTML      = "text/html"
	errorCodeNotFound    = 404
	errorMessageNotFound = "路由未定义，请确认 url 和请求方法是否正确。"
)

func NotFound(c *gin.Context) {
	if strings.Contains(c.GetHeader("Accept"), contentTypeHTML) {
		forum.RenderNotFoundPage(c, component.MessageRouteNotFound)
		return
	}
	httputil.SetPageHeaders(c.Writer.Header())
	c.JSON(http.StatusNotFound, component.DataMap{
		"code":        errorCodeNotFound,
		"msg":         errorMessageNotFound,
		"messageCode": component.MessageRouteNotFound,
	})
}
