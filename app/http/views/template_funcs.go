package views

import (
	"html/template"

	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/templateengine"
	"github.com/leancodebox/GooseForum/resource"
)

func templateFuncs() template.FuncMap {
	funcs := templateengine.Funcs()
	funcs["SafeHTML"] = safeHTML
	funcs["avatarTone"] = avatarTone
	funcs["deploymentID"] = resource.DeploymentID
	funcs["t"] = i18n.T
	funcs["ResourceEntry"] = resourceEntry
	funcs["LayoutStylesheet"] = layoutStylesheet
	return funcs
}

// Only for already rendered posts, agreements and administrator markup.
// This is a trust assertion, not an HTML sanitizer.
func safeHTML(s string) template.HTML { return template.HTML(s) }

// Match the eight colors in static/css/avatar-tones.css.
func avatarTone(id uint64) uint64 { return id % 8 }
