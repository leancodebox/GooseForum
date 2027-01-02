// Package views renders forum and admin pages using the shared page contract.
package views

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/templateengine"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
	"github.com/leancodebox/GooseForum/resource"
)

var pages = templateengine.Engine{
	Pages:    "templates/pages",
	Shared:   []string{"templates/layout", "templates/partials"},
	Required: requiredTemplates(),
	Funcs:    templateFuncs(),
}

// ReloadTemplates loads the initial set before the HTTP listener opens.
// A failed development reload leaves the previous set available.
func ReloadTemplates() error {
	err := pages.Reload(resource.GetTemplateFS())
	if err != nil {
		slog.Error("failed to load resource templates", "err", err)
	}
	return err
}

// HasPage checks the component mapping before handlers build a layout.
func HasPage(component page.Component) bool {
	_, ok := pageTemplates[component]
	return ok
}

// RenderPage writes the initial HTML document for a React page.
func RenderPage(c *gin.Context, status int, payload page.Payload, lang string) {
	name := pageTemplates[payload.Component]
	if err := renderHTML(pages.Current(), c.Writer, status, name, templateData{
		Bundle:  sitebundle.Site.Current(),
		Payload: payload,
		Lang:    lang,
	}); err != nil {
		httputil.DocumentError(c, name, err)
	}
}
