package controllers

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
)

const (
	contentTypeHTML      = "text/html"
	errorCodeNotFound    = 404
	errorMessageNotFound = "路由未定义，请确认 url 和请求方法是否正确。"
)

func NotFound(c fiber.Ctx) {
	if strings.Contains(c.Get("Accept"), contentTypeHTML) {
		forum.RenderNotFoundPage(c, component.MessageRouteNotFound)
		return
	}
	c.Status(http.StatusNotFound).JSON(component.DataMap{
		"code":        errorCodeNotFound,
		"msg":         errorMessageNotFound,
		"messageCode": component.MessageRouteNotFound,
	})
}
