package views

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/templateengine"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/resource"
)

func templateFixtures() map[string]templateData {
	meta := page.Meta{
		Title:       "Goose & Forum 测试",
		Description: "A <forum> discussion",
		Canonical:   "https://example.org/",
		OpenGraph:   &page.OpenGraphMeta{Title: "Discussion", PublishedTime: "2026-01-01T00:00:00Z"},
		JSONLD:      map[string]string{"@type": "DiscussionForumPosting", "headline": "Discussion"},
	}
	fixture := func(props any) templateData {
		p := page.Payload{Props: props, Meta: meta, URL: "/", Version: page.Version}
		p.Layout.Site.Name = "GooseForum"
		p.Layout.Theme.Current = "gf-light"
		return templateData{Payload: p, Lang: "en"}
	}
	var home page.HomeProps
	var members page.MembersPageProps
	categories := page.CategoriesPageProps{Total: 20}
	var detail page.TopicDetailProps
	detail.Topic = page.TopicDetailPayload{ID: 123, Title: "Performance & rendering", Author: page.TopicAuthorPayload{ID: 1, Username: "author"}, ReplyCount: 19}
	for i := 1; i <= 20; i++ {
		id := uint64(i)
		author := page.TopicAuthorPayload{ID: id, Username: fmt.Sprintf("user%d", i), Nickname: "论坛用户"}
		members.Members = append(members.Members, page.MemberDirectoryPayload{
			ID: id, Username: author.Username, Nickname: author.Nickname, Bio: "Go & HTML", TopicCount: uint(i), ReplyCount: uint(i * 10),
		})
		categories.Categories = append(categories.Categories, page.CategoryDirectoryPayload{
			ID: id, Name: fmt.Sprintf("Category %d", i), URL: fmt.Sprintf("/c/general/%d", i), Description: "Go & HTML", TopicCount: int64(i),
		})
		date := "2026-01-01 12:00:00"
		home.Topics = append(home.Topics, page.TopicPayload{
			ID:             id,
			Title:          fmt.Sprintf("讨论 %d: Go & HTML", i),
			Description:    "A discussion about server rendering.",
			URL:            fmt.Sprintf("/p/post/%d", i),
			Author:         author,
			Categories:     []page.TopicCategoryPayload{{Name: "General", URL: "/c/general/1"}},
			ReplyCount:     id,
			ViewCount:      id * 10,
			LastUpdateTime: date,
		})
		content := fmt.Sprintf("Reply number %d. 这是一段包含中文和 English 的普通讨论内容。", i)
		detail.PostStream.Posts = append(detail.PostStream.Posts, page.PostPayload{
			ID:              id,
			PostNo:          id,
			Author:          author,
			Content:         content,
			RenderedContent: "<p>" + content + "</p>\n",
			CreatedAt:       date,
		})
	}
	return map[string]templateData{
		"user.gohtml":       fixture(page.UserProfileProps{User: &vo.UserCard{Username: "author", Nickname: "作者"}, Topics: home.Topics}),
		"members.gohtml":    fixture(members),
		"categories.gohtml": fixture(categories),
		"category.gohtml":   fixture(page.CategoryPageProps{Topics: home.Topics}),
		"home.gohtml":       fixture(home),
		"topic.gohtml":      fixture(detail),
		"app_shell.gohtml":  fixture(nil),
	}
}

// Time only template execution, JSON encoding or output copying. Build the
// fixtures and warm up html/template's contextual escaping outside the loop.
func BenchmarkTemplate(b *testing.B) {
	for name, data := range templateFixtures() {
		reg := pages.Current()
		var buf bytes.Buffer
		if err := reg.Execute(&buf, name, data); err != nil {
			b.Fatal(err)
		}
		html := bytes.Clone(buf.Bytes())
		b.Run(name+"/execute", func(b *testing.B) {
			for b.Loop() {
				buf.Reset()
				if err := reg.Execute(&buf, name, data); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(len(html)), "response-B/op")
		})
		b.Run(name+"/json", func(b *testing.B) {
			for b.Loop() {
				templateengine.EmbeddedJSON(data.Payload)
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
		if _, err := pages.Parse(resource.GetTemplateFS()); err != nil {
			b.Fatal(err)
		}
	}
}

type countHTMLWriter struct {
	header      http.Header
	calls, size int
}

func (w *countHTMLWriter) Header() http.Header { return w.header }
func (w *countHTMLWriter) WriteHeader(int)     {}
func (w *countHTMLWriter) Write(p []byte) (int, error) {
	w.calls++
	w.size += len(p)
	return len(p), nil
}

// BenchmarkHTMLResponse includes document headers and the HTTP buffer, but no network or compression.
func BenchmarkHTMLResponse(b *testing.B) {
	fixtures := templateFixtures()
	for _, name := range []string{"app_shell", "home", "topic", "long_topic"} {
		file := strings.TrimPrefix(name, "long_") + ".gohtml"
		data := fixtures[file]
		if name == "long_topic" {
			detail := data.Payload.Props.(page.TopicDetailProps)
			p := &detail.PostStream.Posts[0]
			p.Content = strings.Repeat("中文 Go HTML & long article.\n", 4096)
			p.RenderedContent = "<p>" + p.Content + "</p>"
			data.Payload.Props = detail
		}
		b.Run(name, func(b *testing.B) {
			w := &countHTMLWriter{header: make(http.Header)}
			for b.Loop() {
				w.calls, w.size = 0, 0
				if err := renderHTML(pages.Current(), w, 200, file, data); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(w.calls), "writes/op")
			b.ReportMetric(float64(w.size), "html-B/op")
		})
	}
}
