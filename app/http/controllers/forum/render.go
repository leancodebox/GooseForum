package forum

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/Masterminds/sprig/v3"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/render"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
	"github.com/leancodebox/GooseForum/resource"
)

type templateRegistry struct {
	templates map[string]*template.Template
}

type templateData struct {
	Bundle  *sitebundle.Bundle
	Payload PagePayload
	Lang    string
}

var currentRegistry atomic.Pointer[templateRegistry]
var errCurrentRegistry error

func init() {
	errCurrentRegistry = ReloadTemplates()
}

// ReloadTemplates publishes only complete registries. Existing requests keep
// their original templates if a developer saves a file with a syntax error.
func ReloadTemplates() error {
	return reloadTemplates(resource.GetTemplateFS())
}

func reloadTemplates(files fs.FS) error {
	registry, err := newRegistry(files)
	if err != nil {
		slog.Error("failed to load resource templates", "err", err)
		return err
	}
	currentRegistry.Store(registry)
	return nil
}

func newRegistry(fileSystem fs.FS) (*templateRegistry, error) {
	// Clone only the helpers used by the bundled pages. Keep Sprig's
	// override of the built-in slice function even for custom templates.
	all := sprig.FuncMap()
	registry, err := parseRegistry(fileSystem, template.FuncMap{"dict": all["dict"], "mod": all["mod"], "slice": all["slice"]})
	if err != nil && strings.Contains(err.Error(), "not defined") {
		return parseRegistry(fileSystem, all)
	}
	return registry, err
}

func parseRegistry(fileSystem fs.FS, helpers template.FuncMap) (*templateRegistry, error) {
	base := template.New("goose_resource").
		Funcs(templateFuncs()).
		Funcs(helpers)

	sharedFiles, err := templateFiles(fileSystem, "templates/layout", "templates/partials")
	if err != nil {
		return nil, err
	}
	if _, err := base.ParseFS(fileSystem, sharedFiles...); err != nil {
		return nil, err
	}

	registry := &templateRegistry{templates: map[string]*template.Template{}}
	err = fs.WalkDir(fileSystem, "templates/pages", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".gohtml") {
			return nil
		}
		tmpl, err := base.Clone()
		if err != nil {
			return err
		}
		if _, err := tmpl.ParseFS(fileSystem, path); err != nil {
			return err
		}
		if err := validatePageTemplate(tmpl, d.Name()); err != nil {
			return fmt.Errorf("validate %s: %w", path, err)
		}
		registry.templates[d.Name()] = tmpl
		return nil
	})
	if err != nil {
		return nil, err
	}
	return registry, nil
}

// html/template checks references and escaping on first execution. It checks
// both branches, so a false condition avoids evaluating page data and helpers.
func validatePageTemplate(tmpl *template.Template, name string) error {
	check, err := tmpl.New("__goose_validate_page").Parse(fmt.Sprintf(`{{if .}}{{template %q .}}{{end}}`, name))
	if err != nil {
		return err
	}
	return check.Execute(io.Discard, nil)
}

func templateFiles(fileSystem fs.FS, roots ...string) ([]string, error) {
	var files []string
	for _, root := range roots {
		err := fs.WalkDir(fileSystem, root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".gohtml") {
				return nil
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func (r *templateRegistry) render(w http.ResponseWriter, name string, data any) error {
	tmpl, ok := r.templates[name]
	if !ok {
		return fmt.Errorf("template %s not found", name)
	}
	httputil.SetDocumentSecurityHeaders(w.Header())
	html := render.HTML{Template: tmpl, Name: name, Data: data}
	return html.Render(w)
}

func renderPage(c *gin.Context, templateName string, payload PagePayload) {
	renderPageWithStatus(c, http.StatusOK, templateName, payload)
}

func renderAppShell(c *gin.Context, payload PagePayload) {
	renderPage(c, "app_shell.gohtml", payload)
}

func renderPageWithStatus(c *gin.Context, status int, templateName string, payload PagePayload) {
	payload.Layout.Icons = pageIcons(payload)
	c.Status(status)
	c.Header("Cache-Control", "no-store")
	c.Header("Vary", "X-Goose-Page, Accept")
	if isPageRequest(c) {
		c.JSON(status, payload)
		return
	}
	registry := currentRegistry.Load()
	if registry == nil {
		if errCurrentRegistry != nil {
			c.String(http.StatusInternalServerError, errCurrentRegistry.Error())
			return
		}
		c.String(http.StatusInternalServerError, "resource template registry is not initialized")
		return
	}
	if err := registry.render(c.Writer, filepath.Base(templateName), templateData{
		Bundle:  sitebundle.Site.Current(),
		Payload: payload,
		Lang:    requestLang(c),
	}); err != nil {
		slog.Error("render resource template failed", "template", templateName, "err", err)
		if !c.Writer.Written() {
			c.Header("Content-Type", "")
		}
		c.String(http.StatusInternalServerError, err.Error())
	}
}

func isPageRequest(c *gin.Context) bool {
	return c.GetHeader("X-Goose-Page") == "true"
}
