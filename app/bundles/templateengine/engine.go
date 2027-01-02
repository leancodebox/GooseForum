// Package templateengine parses GoHTML pages with isolated definitions and shared layouts.
package templateengine

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"path"
	"strings"
	"sync/atomic"
	"text/template/parse"
)

// Engine configuration must remain unchanged after first use.
type Engine struct {
	Pages    string
	Shared   []string
	Required []string
	Funcs    template.FuncMap
	current  atomic.Pointer[Registry]
}

type Registry struct {
	templates map[string]*template.Template
}

// Current returns nil until the first successful reload.
func (e *Engine) Current() *Registry { return e.current.Load() }

// Execute uses the current snapshot for one complete page.
func (e *Engine) Execute(w io.Writer, name string, data any) error {
	return e.Current().Execute(w, name, data)
}

// Reload only publishes complete registries. In-flight requests retain their snapshot.
func (e *Engine) Reload(files fs.FS) error {
	r, err := e.Parse(files)
	if err != nil {
		return err
	}
	e.current.Store(r)
	return nil
}

// Has reports whether a page is available without exposing the mutable template.
func (r *Registry) Has(name string) bool { return r != nil && r.templates[name] != nil }

func (r *Registry) Execute(w io.Writer, name string, data any) error {
	if r == nil {
		return fmt.Errorf("template registry not initialized")
	}
	t := r.templates[name]
	if t == nil {
		return fmt.Errorf("template %s not found", name)
	}
	return t.ExecuteTemplate(w, name, data)
}

// ParseFile validates a standalone page without loading layouts or other pages.
func ParseFile(files fs.FS, filename string) (*template.Template, error) {
	t, err := template.ParseFS(files, filename)
	if err != nil {
		return nil, err
	}
	if err := validatePageTemplate(t, path.Base(filename)); err != nil {
		return nil, fmt.Errorf("validate %s: %w", filename, err)
	}
	return t, nil
}

func (e *Engine) Parse(fileSystem fs.FS) (*Registry, error) {
	base := template.New("goose_resource").Funcs(e.Funcs)
	sharedFiles, err := templateFiles(fileSystem, e.Shared...)
	if err != nil {
		return nil, err
	}
	if len(sharedFiles) > 0 {
		if _, err := base.ParseFS(fileSystem, sharedFiles...); err != nil {
			return nil, err
		}
	}
	pages, err := templateFiles(fileSystem, e.Pages)
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no .gohtml pages in %s", e.Pages)
	}
	registry := &Registry{templates: make(map[string]*template.Template, len(pages))}
	for _, filename := range pages {
		name := path.Base(filename)
		if registry.Has(name) {
			return nil, fmt.Errorf("duplicate template name %q at %s", name, filename)
		}
		tmpl, err := base.Clone()
		if err != nil {
			return nil, err
		}
		if _, err := tmpl.ParseFS(fileSystem, filename); err != nil {
			return nil, err
		}
		if err := validatePageTemplate(tmpl, name); err != nil {
			return nil, fmt.Errorf("validate %s: %w", filename, err)
		}
		registry.templates[name] = tmpl
	}
	for _, name := range e.Required {
		if !registry.Has(name) || parse.IsEmptyTree(registry.templates[name].Lookup(name).Tree.Root) {
			return nil, fmt.Errorf("required template %q missing or empty", name)
		}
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
