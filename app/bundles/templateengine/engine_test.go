package templateengine

import (
	"bytes"
	"testing"
	"testing/fstest"
)

func TestFailedReloadKeepsPreviousRegistry(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"syntax":           {"pages/home.gohtml": {Data: []byte("{{if .Topics}}")}},
		"missing partial":  {"pages/home.gohtml": {Data: []byte(`{{template "missing.gohtml" .}}`)}},
		"unclosed URL":     {"pages/home.gohtml": {Data: []byte(`<a href="`)}},
		"missing required": {"pages/other.gohtml": {Data: []byte("other")}},
		"blank required":   {"pages/home.gohtml": {Data: []byte("  {{/* incomplete save */}} ")}},
		"empty":            {"pages/readme.txt": {}},
		"duplicate":        {"pages/home.gohtml": {}, "pages/sub/home.gohtml": {}},
	} {
		t.Run(name, func(t *testing.T) {
			engine := Engine{Pages: "pages", Required: []string{"home.gohtml"}}
			if err := engine.Reload(fstest.MapFS{"pages/home.gohtml": {Data: []byte("original")}}); err != nil {
				t.Fatal(err)
			}
			before := engine.Current()

			if err := engine.Reload(files); err == nil {
				t.Error("invalid registry accepted")
			}
			if engine.Current() != before {
				t.Error("failed reload replaced the active registry")
			}
		})
	}
}

func TestPageDefinitionsAreIsolated(t *testing.T) {
	engine := Engine{Pages: "views", Shared: []string{"shared"}, Funcs: Funcs()}
	files := fstest.MapFS{
		"shared/layout.gohtml": {Data: []byte(`{{define "layout"}}{{block "body" .}}{{end}}{{end}}`)},
		"views/a.gohtml":       {Data: []byte(`{{template "layout" .}}{{define "body"}}{{Nl2br .}}{{end}}`)},
		"views/b.gohtml":       {Data: []byte(`{{template "layout" .}}{{define "body"}}{{.}}{{end}}`)},
	}
	if err := engine.Reload(files); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.gohtml": "&lt;x&gt;<br>ok", "b.gohtml": "&lt;x&gt;\nok"} {
		var out bytes.Buffer
		if err := engine.Current().Execute(&out, name, "<x>\nok"); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("%s: got %q, want %q", name, out.String(), want)
		}
	}
}

func TestParseFileValidatesBeforeRendering(t *testing.T) {
	files := fstest.MapFS{"view.gohtml": {Data: []byte(`{{template "missing" .}}`)}}
	if _, err := ParseFile(files, "view.gohtml"); err == nil {
		t.Fatal("accepted missing template")
	}
}
