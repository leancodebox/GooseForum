package oneboxservice

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"gorm.io/gorm"
)

func testPolicy() policy {
	return policy{pageConfig.OneboxSettings{Enabled: true, Domains: []string{"go.dev", "forum.test", "127.0.0.1"}}, "forum.test", "https://forum.test"}
}

func TestStandalone(t *testing.T) {
	p := testPolicy()
	const u = "https://go.dev/doc/gc-guide"
	for _, version := range []uint8{0, 1} {
		for _, src := range []string{"- " + u, "> " + u, "<" + u + ">", "[" + u + "](" + u + ")", "`" + u + "`", "    " + u, "# " + u} {
			body := markdown2html.PostMarkdownToHTMLVersion(src, version)
			if strings.Contains(body, marker) {
				t.Errorf("unexpected marker for %s: %s", src, body)
			}
		}
		src := u + "#a\n\n" + u + "#b\n\n" + u + "2\n\n" + u + "3"
		body := markdown2html.AnalyzePostContentVersion(src, version).RenderedHTML
		_, links := p.parse(body)
		if !strings.Contains(body, marker) || len(links) != 3 || links[0].address.String() != u || links[1].address.String() != u+"2" {
			t.Fatalf("unexpected candidates: %s", body)
		}
	}
}

func TestOneboxModes(t *testing.T) {
	const u = "https://go.dev/doc"
	for _, version := range []uint8{0, 1} {
		p := testPolicy()
		body := markdown2html.PostMarkdownToHTMLVersion("before\n"+u+"\n"+u+"2\nsee <"+u+"3> "+u+"3 https://go.dev "+u+"4\n"+u+"5\n"+u+"6", version)
		_, links := p.parse(body)
		if len(links) != 5 || links[0].inline || links[1].inline || !links[2].inline || !links[3].inline || links[4].inline || links[4].address.Path != "/doc5" {
			t.Fatal(body)
		}
		rows := []posts.LinkPreview{{URLHash: links[0].key, Title: "Card"}, {URLHash: links[2].key, Title: "Title", Cover: "unexpected.jpg"}}
		isolated := render("", nil, links, rows, nil, true)
		if strings.Contains(isolated, "before") || strings.Contains(isolated, "unexpected.jpg") || strings.Count(isolated, "data-onebox-source") != 2 || !strings.Contains(isolated, `class="onebox-inline"`) || !strings.Contains(isolated, ">Title</a>") {
			t.Fatal(isolated)
		}
		full := p.expand(body, rows)
		if !strings.Contains(full, "before") || strings.Count(full, ">"+u+"3</a>") != 1 || !strings.Contains(full, ">Title</a>") {
			t.Fatal(full)
		}
		off := false
		p.Cards, p.MaxPerPost = &off, 1
		if _, only := p.parse(body); len(only) != 1 || !only[0].inline {
			t.Fatal("card switch or limit ignored")
		}
		p.InlineTitles = &off
		if _, only := p.parse(body); len(only) != 0 {
			t.Fatal("inline switch ignored")
		}
		p = testPolicy()
		p.BlockedDomains = []string{"go.dev"}
		for _, all := range []bool{false, true} {
			p.AllowAll = all
			if p.target(u) != nil {
				t.Fatal("blocklist ignored")
			}
		}
	}
}

func TestAllowAll(t *testing.T) {
	p := testPolicy()
	p.Domains = nil
	const url = "https://docs.example.org/guide"
	if p.active() || p.target(url) != nil {
		t.Fatal("empty allowlist enabled previews")
	}
	p.AllowAll = true
	if !p.active() || p.target(url) == nil {
		t.Fatal("public domain blocked in all mode")
	}
	for _, raw := range []string{"https://forum.test/", "https://127.0.0.1/", "https://localhost/", "http://docs.example.org", url + "?token=1", "https://docs.example.org:8888/"} {
		if p.target(raw) != nil {
			t.Errorf("allowAll bypassed URL policy for %s", raw)
		}
	}
	p.Enabled = false
	if p.active() || p.target(url) != nil {
		t.Fatal("allowAll bypassed master switch")
	}
}

func TestPolicy(t *testing.T) {
	p := testPolicy()
	for _, s := range []string{"https://forum.test", "https://127.0.0.1", "https://go.dev:8080", "https://x.go.dev", "http://go.dev", "https://me@go.dev", "https://go.dev?token=1", "https://go.dev.evil.test"} {
		if p.target(s) != nil {
			t.Errorf("accepted %s", s)
		}
	}
	valid := netip.MustParseAddr("8.8.8.8")
	if !publicAddresses([]netip.Addr{valid}) {
		t.Fatal("rejected public address")
	}
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "10.1.0.1", "::1", "fc00::1", "::ffff:127.0.0.1", "64:ff9b::1", "100.64.1.2", "2001:db8::1"} {
		if publicAddresses([]netip.Addr{valid, netip.MustParseAddr(s)}) {
			t.Errorf("accepted mixed response with %s", s)
		}
	}
}

func TestTrackingParametersOnlyAffectFetch(t *testing.T) {
	p := testPolicy()
	p.AllowAll = true
	const page = "https://www.bilibili.com/video/BV1qCCnz2Enx/"
	for _, suffix := range []string{"?spm_id_from=333.337.search-card.all.click", "?utm_source=forum&spm_id_from=search#test"} {
		body := markdown2html.PostMarkdownToHTMLVersion(page+suffix, 1)
		_, links := p.parse(body)
		if len(links) != 1 || links[0].address.String() != page || links[0].key != p.candidateKeys(markdown2html.PostMarkdownToHTML(page))[0] {
			t.Fatal(body)
		}
		card := p.expand(body, []posts.LinkPreview{{URLHash: links[0].key, Title: "Video"}})
		if !strings.Contains(card, "spm_id_from%3D") || !strings.Contains(card, "onebox-title") {
			t.Fatal(card)
		}
	}
	for _, q := range []string{"?spm_id_from=a&token=secret", "?signature=abc", "?utm_medium=x;key=y", "?id=42"} {
		if p.pageTarget(page+q) != nil {
			t.Fatal("unsafe or meaningful query discarded", q)
		}
	}
}

func TestBilibiliPresentation(t *testing.T) {
	p := testPolicy()
	p.AllowAll = true
	body := markdown2html.PostMarkdownToHTML("https://www.bilibili.com/video/BV1qCCnz2Enx/")
	_, links := p.parse(body)
	row := posts.LinkPreview{URLHash: links[0].key, Title: "测试_哔哩哔哩_bilibili", Description: "视频播放量 2, 视频作者 小冰single, 作者简介 其他内容"}
	card := p.expand(body, []posts.LinkPreview{row})
	if !strings.Contains(card, ">测试</span>") || !strings.Contains(card, "小冰single · 视频") || strings.Contains(card, "视频播放量") {
		t.Fatal(card)
	}
	row.Description = "视频播放量 2, 视频作者 未截取完整"
	if strings.Contains(p.expand(body, []posts.LinkPreview{row}), "onebox-description") {
		t.Fatal("partial metadata should be omitted")
	}
}

func TestGithubRepository(t *testing.T) {
	p := testPolicy()
	p.AllowAll = true
	body := markdown2html.PostMarkdownToHTML("https://github.com/leancodebox/GooseForum")
	keys := p.candidateKeys(body)
	if len(keys) != 1 {
		t.Fatal(body)
	}
	card := p.expand(body, []posts.LinkPreview{{URLHash: keys[0], Title: "GitHub - leancodebox/GooseForum: A forum"}})
	if !strings.Contains(card, `data-provider="github"`) || !strings.Contains(card, "GitHub · leancodebox/GooseForum") || !strings.Contains(card, ">A forum<") {
		t.Fatal(card)
	}
}

func TestMetadata(t *testing.T) {
	m := metadata(strings.NewReader(`<html><head><title>Fallback</title><meta name="description" content="Short &amp; sweet"><meta content=" Go   文档 " property="og:title"></head><body><meta property="og:title" content="wrong">`))
	if m.title != "Go 文档" || m.description != "Short & sweet" {
		t.Fatalf("%s / %s", m.title, m.description)
	}
}

func TestExpandWindow(t *testing.T) {
	db := dbconnect.Connect()
	p := testPolicy()
	body := markdown2html.PostMarkdownToHTMLVersion("https://go.dev/doc/gc-guide#test", 1)
	_, links := p.parse(body)
	if len(links) != 1 {
		t.Fatal(body)
	}
	row := posts.LinkPreview{URLHash: links[0].key, Title: "<img> & title", Description: "A guide"}
	count := 0
	if err := db.Callback().Query().Before("gorm:query").Register("onebox:reads", func(*gorm.DB) { count++ }); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove("onebox:reads")
	for range 20 {
		html := p.expand(body, []posts.LinkPreview{row})
		if !strings.Contains(html, "&lt;img&gt; &amp; title") || !strings.Contains(html, "/outbound?url=") || !strings.Contains(html, "%23test") || !strings.Contains(html, "noreferrer") {
			t.Fatal(html)
		}
	}
	if count != 0 {
		t.Fatalf("20 posts: %d queries", count)
	}
	t.Logf("20 posts: %d additional queries", count)
	p.Domains = nil
	if p.expand(body, []posts.LinkPreview{row}) != body {
		t.Fatal("removed domain still visible")
	}
}
