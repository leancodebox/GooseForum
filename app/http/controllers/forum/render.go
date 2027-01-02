package forum

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/http/views"
)

func renderPage(c *gin.Context, spec Page) {
	httputil.SetPageHeaders(c.Writer.Header())
	if !views.HasPage(spec.Component) {
		slog.Error("unknown page component", "component", spec.Component)
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	if spec.Status == 0 {
		spec.Status = http.StatusOK
	}
	payload := spec.buildPayload(c)
	if c.GetHeader("X-Goose-Page") == "true" {
		c.JSON(spec.Status, payload)
		return
	}
	views.RenderPage(c, spec.Status, payload, requestLang(c))
}

func requestLang(c *gin.Context) string {
	return component.RequestLang(c)
}
