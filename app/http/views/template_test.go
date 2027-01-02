package views

import (
	"bytes"
	"encoding/json"
	"html/template"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/bundles/templateengine"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/resource"
)

func TestTemplateJSONOutputEquivalent(t *testing.T) {
	funcs := templateFuncs()
	funcs["json"] = func(v any) template.JS { return template.JS(jsonopt.Encode(v)) }
	reference := templateengine.Engine{Pages: pages.Pages, Shared: pages.Shared, Funcs: funcs}
	ref, err := reference.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatal(err)
	}
	fixtures := templateFixtures()
	fixtures["admin.gohtml"] = templateData{Payload: page.Payload{Props: page.ManageHomeProps{}}, Lang: "en"}
	for name, data := range fixtures {
		data.Payload.Meta.Title = "中文 + <>&\x00'\" </script>\n"

		var want bytes.Buffer
		got := httptest.NewRecorder()
		if err := ref.Execute(&want, name, data); err != nil {
			t.Fatal(err)
		}
		if err := renderHTML(pages.Current(), got, 200, name, data); err != nil {
			t.Fatal(err)
		}
		// A changed opening tag would silently fall back to allocating a second payload.
		script := payloadScriptOpen + jsonopt.Encode(data.Payload) + "</script>"
		if bytes.Count(got.Body.Bytes(), []byte(script)) != 1 {
			t.Errorf("%s: expected one directly encodable payload script", name)
		}
		if !bytes.Equal(want.Bytes(), got.Body.Bytes()) {
			t.Errorf("%s: embedded JSON changed page output", name)
		}
	}
}

func TestCustomTemplateHelpers(t *testing.T) {
	files := fstest.MapFS{
		"templates/layout/app.gohtml":          {Data: []byte(`{{define "layout"}}hello{{end}}`)},
		"templates/partials/topic_list.gohtml": {Data: []byte(`{{define "partials/topic_list.gohtml"}}{{if .Topics}}{{range .Topics}}{{avatarTone .Author.ID}}:{{.Author.DisplayName}};{{end}}{{end}}{{end}}`)},
		"templates/pages/home.gohtml":          {Data: []byte(`{{template "partials/topic_list.gohtml" .}}`)},
	}
	custom := templateengine.Engine{Pages: pages.Pages, Shared: pages.Shared, Funcs: templateFuncs()}
	reg, err := custom.Parse(files)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	props := page.HomeProps{Topics: []page.TopicPayload{
		{Author: page.TopicAuthorPayload{ID: 7, Nickname: " hello & Go "}},
		{Author: page.TopicAuthorPayload{ID: 8, Nickname: " ", Username: "user<8>"}},
	}}
	if err := reg.Execute(&out, "home.gohtml", props); err != nil {
		t.Fatal(err)
	}
	if out.String() != "7:hello &amp; Go;0:user&lt;8&gt;;" {
		t.Fatal(out.String())
	}
}

func TestTemplateFuncAllowlist(t *testing.T) {
	want := []string{"LayoutStylesheet", "Nl2br", "ResourceEntry", "SafeHTML", "avatarTone", "deploymentID", "json", "t"}
	if got := slices.Sorted(maps.Keys(templateFuncs())); !slices.Equal(got, want) {
		t.Errorf("template functions = %v, want %v", got, want)
	}
}

func TestEmbeddedJSONEquivalent(t *testing.T) {
	for _, v := range []any{nil, "", "</script><script> &+\u2028\u2029", json.RawMessage(`{"a": "<>"}`)} {
		encoded, err := templateengine.EmbeddedJSON(v)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(encoded), jsonopt.Encode(v); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
}

func TestConcurrentTemplateReload(t *testing.T) {
	data := templateFixtures()["home.gohtml"]
	var want bytes.Buffer
	if err := pages.Current().Execute(&want, "home.gohtml", data); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 10 {
				out := httptest.NewRecorder()
				if err := renderHTML(pages.Current(), out, 200, "home.gohtml", data); err != nil || !bytes.Equal(out.Body.Bytes(), want.Bytes()) {
					t.Errorf("concurrent render differs: %v", err)
					return
				}
			}
		})
	}
	for range 3 {
		if err := ReloadTemplates(); err != nil {
			t.Error(err)
		}
	}
	wg.Wait()
}

func TestPayloadJSONOutsideScriptUsesContextualEscaping(t *testing.T) {
	files := fstest.MapFS{"pages/custom.gohtml": {Data: []byte(`<div title="{{.WritePayloadJSON}}"></div>`)}}
	engine := templateengine.Engine{Pages: "pages"}
	reg, err := engine.Parse(files)
	if err != nil {
		t.Fatal(err)
	}
	data := templateData{Payload: page.Payload{Props: `" onclick="x`}}
	var want bytes.Buffer
	if err := reg.Execute(&want, "custom.gohtml", data); err != nil {
		t.Fatal(err)
	}
	got := httptest.NewRecorder()
	if err := renderHTML(reg, got, 200, "custom.gohtml", data); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Body.Bytes(), want.Bytes()) || strings.Contains(got.Body.String(), `onclick="`) {
		t.Fatal("JSON bypassed attribute escaping")
	}
}

func TestPayloadEncodingErrorDoesNotCommitDocument(t *testing.T) {
	for _, name := range []string{"app_shell.gohtml", "admin.gohtml"} {
		data := templateData{Payload: page.Payload{Props: make(chan int)}, Lang: "en"}
		response := httptest.NewRecorder()
		err := renderHTML(pages.Current(), response, 201, name, data)
		if err == nil || response.Code == 201 || response.Body.Len() != 0 {
			t.Errorf("%s: expected encoding error before response commit, got %v, status %d, %d bytes", name, err, response.Code, response.Body.Len())
		}
	}
}

func TestMain(m *testing.M) {
	if err := ReloadTemplates(); err != nil {
		panic(err)
	}
	m.Run()
}
