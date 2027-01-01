package forum

import (
	"encoding/json"
	"html/template"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/resource"
)

var templateFuncMap = template.FuncMap{
	"deploymentID": resource.DeploymentID,
	"SafeHTML": func(s string) template.HTML {
		return template.HTML(s)
	},
	"Nl2br": func(text string) template.HTML {
		escaped := template.HTMLEscapeString(text)
		result := strings.ReplaceAll(escaped, "\n", "<br>")
		return template.HTML(result)
	},
	"json": embeddedJSON,
	// t localizes a server-rendered string, e.g. {{ t .Lang "search" }}.
	// Extra args are alternating name/value pairs for {name} placeholders.
	"t": i18n.T,
}

// requestLang resolves and normalizes the request locale. It delegates to
// component.RequestLang so the templates and the activation page share one
// source of truth. The normalized value is also safe as an <html lang> value.
func requestLang(c fiber.Ctx) string {
	return component.RequestLang(c)
}

// Keep the default HTML escaping. Encoder writes directly to the builder
// instead of copying the marshaled bytes again to obtain a string.
func embeddedJSON(v any) template.JS {
	var b strings.Builder
	if err := json.NewEncoder(&b).Encode(v); err != nil {
		return ""
	}
	return template.JS(strings.TrimSuffix(b.String(), "\n"))
}
