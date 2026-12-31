package forum

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/resource"
)

func templateFixtures() map[string]templateData {
	meta := PageMeta{
		Title:       "Goose & Forum 测试",
		Description: "A <forum> discussion",
		Canonical:   "https://example.org/",
		OpenGraph:   &OpenGraphMeta{Title: "Discussion", PublishedTime: "2026-01-01T00:00:00Z"},
		JSONLD:      map[string]string{"@type": "DiscussionForumPosting", "headline": "Discussion"},
	}
	page := func(props any) templateData {
		p := PagePayload{Props: props, Meta: meta, URL: "/", Version: payloadVersion}
		p.Layout.Site.Name = "GooseForum"
		p.Layout.Theme.Current = "gf-light"
		return templateData{Payload: p, Lang: "en"}
	}
	var home HomeProps
	var members MembersPageProps
	categories := CategoriesPageProps{Total: 20}
	var detail TopicDetailProps
	detail.Topic = TopicDetailPayload{ID: 123, Title: "Performance & rendering", Author: TopicAuthorPayload{ID: 1, Username: "author"}, ReplyCount: 19}
	for i := 1; i <= 20; i++ {
		id := uint64(i)
		author := TopicAuthorPayload{ID: id, Username: fmt.Sprintf("user%d", i), Nickname: "论坛用户"}
		members.Members = append(members.Members, MemberDirectoryPayload{
			ID: id, Username: author.Username, Nickname: author.Nickname, Bio: "Go & HTML", TopicCount: uint(i), ReplyCount: uint(i * 10),
		})
		categories.Categories = append(categories.Categories, CategoryDirectoryPayload{
			ID: id, Name: fmt.Sprintf("Category %d", i), URL: fmt.Sprintf("/c/general/%d", i), Description: "Go & HTML", TopicCount: int64(i),
		})
		date := "2026-01-01 12:00:00"
		home.Topics = append(home.Topics, TopicPayload{
			ID:             id,
			Title:          fmt.Sprintf("讨论 %d: Go & HTML", i),
			Description:    "A discussion about server rendering.",
			URL:            fmt.Sprintf("/p/post/%d", i),
			Author:         author,
			Categories:     []TopicCategoryPayload{{Name: "General", URL: "/c/general/1"}},
			ReplyCount:     id,
			ViewCount:      id * 10,
			LastUpdateTime: date,
		})
		content := fmt.Sprintf("Reply number %d. 这是一段包含中文和 English 的普通讨论内容。", i)
		detail.PostStream.Posts = append(detail.PostStream.Posts, PostPayload{
			ID:              id,
			PostNo:          id,
			Author:          author,
			Content:         content,
			RenderedContent: "<p>" + content + "</p>\n",
			CreatedAt:       date,
		})
	}
	return map[string]templateData{
		"user.gohtml":       page(UserProfileProps{User: &vo.UserCard{Username: "author", Nickname: "作者"}, Topics: home.Topics}),
		"members.gohtml":    page(members),
		"categories.gohtml": page(categories),
		"category.gohtml":   page(CategoryPageProps{Topics: home.Topics}),
		"home.gohtml":       page(home),
		"topic.gohtml":      page(detail),
		"app_shell.gohtml":  page(nil),
	}
}

// Time only template execution, JSON encoding or output copying. Build the
// fixtures and warm up html/template's contextual escaping outside the loop.
func BenchmarkTemplate(b *testing.B) {
	for name, data := range templateFixtures() {
		tmpl := currentRegistry.Load().templates[name]
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
			b.Fatal(err)
		}
		html := bytes.Clone(buf.Bytes())
		b.Run(name+"/execute", func(b *testing.B) {
			for b.Loop() {
				buf.Reset()
				if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(len(html)), "response-B/op")
		})
		b.Run(name+"/json", func(b *testing.B) {
			for b.Loop() {
				embeddedJSON(data.Payload)
			}
		})
		b.Run(name+"/write", func(b *testing.B) {
			for b.Loop() {
				buf.Reset()
				buf.Write(html)
			}
		})
	}
}

func BenchmarkTemplateRegistry(b *testing.B) {
	for b.Loop() {
		if _, err := newRegistry(resource.GetTemplateFS()); err != nil {
			b.Fatal(err)
		}
	}
}

func TestTemplateJSONOutputEquivalent(t *testing.T) {
	ref, err := newRegistry(resource.GetTemplateFS())
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range templateFixtures() {
		data.Payload.Meta.Title = "中文 + <>&\x00'\" </script>\n"
		old := ref.templates[name].Funcs(template.FuncMap{"json": func(v any) template.JS { return template.JS(jsonopt.Encode(v)) }})
		var want, got bytes.Buffer
		if err := old.ExecuteTemplate(&want, name, data); err != nil {
			t.Fatal(err)
		}
		if err := currentRegistry.Load().templates[name].ExecuteTemplate(&got, name, data); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want.Bytes(), got.Bytes()) {
			t.Errorf("%s: embedded JSON changed page output", name)
		}
	}
}

func TestCustomTemplateSprig(t *testing.T) {
	files := fstest.MapFS{
		"templates/layout/app.gohtml":          {Data: []byte(`{{define "layout"}}hello{{end}}`)},
		"templates/partials/topic_list.gohtml": {Data: []byte(`{{define "partials/topic_list.gohtml"}}{{if .Topics}}{{range .Topics}}{{upper .Title}}:{{.URL}};{{end}}{{end}}{{end}}`)},
		"templates/pages/home.gohtml":          {Data: []byte(`{{template "partials/topic_list.gohtml" .}}`)},
	}
	reg, err := newRegistry(files)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reg.templates["home.gohtml"].ExecuteTemplate(&out, "home.gohtml", HomeProps{Topics: []TopicPayload{{Title: "hello & Go", URL: "/x"}}}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "HELLO &amp; GO:/x;" {
		t.Fatal(out.String())
	}
}

func TestEmbeddedJSONEquivalent(t *testing.T) {
	for _, v := range []any{nil, "", "</script><script> &+\u2028\u2029", map[string]any{"bad": make(chan struct{})}, json.RawMessage(`{"a": "<>"}`)} {
		if got, want := string(embeddedJSON(v)), jsonopt.Encode(v); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
}

func TestConcurrentTemplateReload(t *testing.T) {
	data := templateFixtures()["home.gohtml"]
	var want bytes.Buffer
	if err := currentRegistry.Load().templates["home.gohtml"].ExecuteTemplate(&want, "home.gohtml", data); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			var out bytes.Buffer
			for range 10 {
				out.Reset()
				if err := currentRegistry.Load().templates["home.gohtml"].ExecuteTemplate(&out, "home.gohtml", data); err != nil || !bytes.Equal(out.Bytes(), want.Bytes()) {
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

func TestFailedReloadKeepsPreviousRegistry(t *testing.T) {
	before := currentRegistry.Load()
	for name, page := range map[string]string{
		"syntax":          `{{if .Topics}}`,
		"missing partial": `{{template "missing.gohtml" .}}`,
		"unclosed URL":    `<a href="`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(func() { currentRegistry.Store(before) })
			files := fstest.MapFS{
				"templates/layout/app.gohtml":      {Data: []byte("layout")},
				"templates/partials/shared.gohtml": {Data: []byte("partial")},
				"templates/pages/home.gohtml":      {Data: []byte(page)},
			}
			if err := reloadTemplates(files); err == nil {
				t.Error("invalid template accepted")
			}
			if currentRegistry.Load() != before {
				t.Error("failed reload replaced the active registry")
			}
		})
	}
}
