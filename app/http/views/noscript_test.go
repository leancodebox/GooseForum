package views

import (
	"bytes"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/http/page"
)

// Inspect the reader markup separately from the JSON payload, which also
// contains the original text and URLs.
func renderReaderMain(t *testing.T, name string, props any) string {
	t.Helper()
	var out bytes.Buffer
	data := templateData{Lang: "en", Payload: page.Payload{Props: props}}
	if err := pages.Execute(&out, name, data); err != nil {
		t.Fatal(err)
	}
	_, body, found := strings.Cut(out.String(), "<main")
	main, _, closed := strings.Cut(body, "</main>")
	if !found || !closed {
		t.Fatalf("%s: missing reader content", name)
	}
	return main
}

func TestTopicRowsEscapeLinksAndText(t *testing.T) {
	const raw = `<img src=x> & +`
	topics := []page.TopicPayload{{
		Title: raw, URL: "javascript:alert(1)", Description: raw,
		Author:         page.TopicAuthorPayload{ID: 7, Username: "user", Nickname: raw},
		Categories:     []page.TopicCategoryPayload{{Name: raw, URL: "/c/1?a=b&c=d"}, {Name: "tag", URL: "javascript:alert(2)"}},
		LastUpdateTime: raw, ActivityText: "fallback",
	}, {ActivityText: "yesterday"}}
	out := renderReaderMain(t, "home.gohtml", page.HomeProps{Topics: topics})
	if strings.Contains(out, "<img") || strings.Contains(out, "javascript:") || strings.Count(out, `href="#ZgotmplZ"`) != 2 {
		t.Fatalf("unsafe list: %s", out)
	}
	for _, want := range []string{`href="/c/1?a=b&amp;c=d"`, `href="/u/7"`, `<time>yesterday</time>`, `<time>&lt;img src=x&gt; &amp; &#43;</time>`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if strings.Count(out, "gf-crawler-topic-meta") != 1 || strings.Contains(out, "fallback") {
		t.Error("unexpected author metadata or activity fallback")
	}
}

func TestPostMetaEscapesUserContent(t *testing.T) {
	post := page.PostPayload{PostNo: 3, Author: page.TopicAuthorPayload{ID: 5, Username: "<author>"}, CreatedAt: "<date>", ReplyToUsername: "<reply>"}
	out := renderReaderMain(t, "topic.gohtml", page.TopicDetailProps{
		Topic:      page.TopicDetailPayload{ID: 10},
		PostStream: page.PostWindowPayload{Posts: []page.PostPayload{{PostNo: 1}, post}},
	})
	for _, want := range []string{`href="/p/post/10">#1</a>`, `href="/p/post/10/3">#3</a>`, `href="/u/5">&lt;author&gt;</a>`, `<time>&lt;date&gt;</time>`, `@&lt;reply&gt;`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}
