package markdown2html

import (
	"strings"
	"testing"
)

func BenchmarkPostRender(b *testing.B) {
	for _, tc := range []struct{ name, source string }{{"text", "这是一个普通论坛回复。 Thanks for sharing!"}, {"rich", "**Go** [docs](https://go.dev) ![demo](/a.png)"}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				PostMarkdownToHTMLVersion(tc.source, 1)
			}
		})
	}
}

func FuzzNormalizePostHTML(f *testing.F) {
	for _, s := range []string{"普通回复", "a\nb", "'\"&amp;", "\x00\r", "<a href=\"https://go.dev\">Go</a>", "</p><img src=x><p>"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		raw := "<p>" + s + "</p>\n"
		if got, want := normalizePostHTML(raw), normalizePostDOM(raw); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func BenchmarkLongPreview(b *testing.B) {
	content := strings.Repeat("论坛讨论内容 with spaces. ", 2048)
	for b.Loop() {
		ExtractPreviewVersion(content, 100, 1)
	}
}
