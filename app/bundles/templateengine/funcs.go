package templateengine

import (
	"encoding/json"
	"html/template"
	"strings"
)

// Funcs returns a fresh map.
func Funcs() template.FuncMap {
	return template.FuncMap{
		"Nl2br": func(text string) template.HTML {
			escaped := template.HTMLEscapeString(text)
			result := strings.ReplaceAll(escaped, "\n", "<br>")
			return template.HTML(result)
		},
		"json": EmbeddedJSON,
	}
}

// Keep the default HTML escaping. Encoder writes directly to the builder
// instead of copying the marshaled bytes again to obtain a string.
func EmbeddedJSON(v any) (template.JS, error) {
	var b strings.Builder
	if err := json.NewEncoder(&b).Encode(v); err != nil {
		return "", err
	}
	return template.JS(strings.TrimSuffix(b.String(), "\n")), nil
}
