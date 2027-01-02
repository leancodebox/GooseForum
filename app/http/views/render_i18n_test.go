package views

import (
	"bytes"
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode"

	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
	"github.com/leancodebox/GooseForum/resource"
)

// Exercise every required template with its page data, including fields that
// html/template cannot check during parsing.
func TestRequiredPagesRender(t *testing.T) {
	fixtures := templateFixtures()
	for name, props := range map[string]any{
		"admin.gohtml":    page.ManageHomeProps{},
		"error.gohtml":    page.ErrorPageProps{Code: "404", Title: "Not found", MessageCode: "route.notFound"},
		"links.gohtml":    page.LinksPageProps{Groups: []page.LinkGroupPayload{{Links: []page.FriendLinkPayload{{Name: "Example", URL: "/"}}}}},
		"sponsors.gohtml": page.SponsorsPageProps{Sections: []page.SponsorSectionPayload{{Sponsors: []page.SponsorPayload{{Name: "Example"}}}}},
	} {
		fixtures[name] = templateData{Lang: "en", Payload: page.Payload{Props: props}}
	}
	for _, name := range pages.Required {
		t.Run(name, func(t *testing.T) {
			var data any
			if name == "agreement.gohtml" {
				data = AgreementData{Site: "Test", Title: "Terms", Lang: "en", Body: "<p>Terms</p>"}
			} else {
				fixture, ok := fixtures[name]
				if !ok {
					t.Fatal("missing page fixture")
				}
				data = fixture
			}
			var out bytes.Buffer
			if err := pages.Current().Execute(&out, name, data); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "</html>") {
				t.Fatal("incomplete document")
			}
		})
	}
}

func TestExternalSiteEntryIsolatedFromAdmin(t *testing.T) {
	bundle := &sitebundle.Bundle{
		PublishedSlots: []byte(`{"sidebar":{"plugins":[{"settings":{"message":"</script><script>bad()</script>"}}]}}`),
		Settings:       []byte(`{"label":"</script><script>bad()</script>"}`),
		Prefix:         "/site-assets/test/",
		Manifest:       sitebundle.Manifest{ID: "plain", Version: "1.0.0", Entry: "assets/main.js", Styles: []string{"assets/site.css"}},
	}
	for _, name := range []string{"app_shell.gohtml", "admin.gohtml"} {
		response := httptest.NewRecorder()
		if err := renderHTML(pages.Current(), response, 200, name, templateData{Bundle: bundle, Lang: "en"}); err != nil {
			t.Fatal(err)
		}
		html := response.Body.String()
		if strings.Contains(html, "<script>bad()") || name == "app_shell.gohtml" && !strings.Contains(html, `"settings":{"label":"\u003c/script\u003e`) {
			t.Fatalf("unsafe or missing theme settings: %s", html)
		}
		for _, token := range []string{bundle.Prefix + bundle.Entry, bundle.Prefix + bundle.Styles[0], `"id":"plain"`, `"slots":{"sidebar":`, `"message":"\u003c/script\u003e`} {
			if strings.Contains(html, token) != (name == "app_shell.gohtml") {
				t.Fatalf("%s unexpected resource selection for %s", name, token)
			}
		}
	}
}

func TestGlobalPluginUsesBuiltinEntry(t *testing.T) {
	bundle := &sitebundle.Bundle{Manifest: sitebundle.Manifest{ID: sitebundle.Builtin}, PublishedSlots: []byte(`{"@global":{"plugins":[]}}`)}
	for _, name := range []string{"app_shell.gohtml", "admin.gohtml"} {
		response := httptest.NewRecorder()
		if err := renderHTML(pages.Current(), response, 200, name, templateData{Bundle: bundle, Lang: "en"}); err != nil {
			t.Fatal(err)
		}
		html := response.Body.String()
		if strings.Contains(html, "/static/js/site-plugins.js") != (name == "app_shell.gohtml") || strings.Contains(html, `type="module" src=""`) {
			t.Fatalf("wrong entry for %s", name)
		}
	}
}

func TestSiteSplashPrecedesApplicationAssets(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatal(err)
	}
	payloadData := page.Payload{Layout: page.LayoutPayload{Theme: page.ThemePayload{
		Current: "gf-dark", Href: "/site-theme.css", Colors: map[string]string{"gf-dark": "#123456"},
	}}}
	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "app_shell.gohtml", templateData{Payload: payloadData, Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	html := response.Body.String()
	splash := strings.Index(html, `id="goose-splash"`)
	for _, marker := range []string{`<script type="module"`, `id="goose-site-theme-link"`, `id="goose-app"`} {
		if splash < 0 || strings.Index(html, marker) <= splash {
			t.Errorf("expected splash before %s", marker)
		}
	}
	for _, marker := range []string{"--splash-bg: #123456", `aria-label="Loading"`, ">Reload page</a>"} {
		if !strings.Contains(html, marker) {
			t.Errorf("missing splash content %q", marker)
		}
	}
}

func TestExternalTagsRenderOnceInBothDocumentHeads(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatal(err)
	}
	const tag = `<script defer src="/site-script.js"></script>`
	payloadData := page.Payload{Layout: page.LayoutPayload{Site: page.SitePayload{ExternalLinks: tag}}}
	for _, name := range []string{"app_shell.gohtml", "admin.gohtml"} {
		response := httptest.NewRecorder()
		if err := renderHTML(reg, response, 200, name, templateData{Payload: payloadData, Lang: "en"}); err != nil {
			t.Fatal(err)
		}
		head, _, ok := strings.Cut(response.Body.String(), "</head>")
		if slot := strings.Index(response.Body.String(), `id="goose-layout-style"`); slot <= strings.Index(head, tag) {
			t.Errorf("%s: expected layout stylesheet slot after external tags", name)
		}
		if !ok || strings.Count(head, tag) != 1 {
			t.Errorf("%s: expected one configured script in head", name)
		}
	}
}

func TestAdminLayoutRendersSharedTheme(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	payload := page.Payload{
		Layout: page.LayoutPayload{
			Site:  page.SitePayload{Name: "GooseForum"},
			Theme: page.ThemePayload{Current: "gf-dark", Href: "/site-theme.css?v=test", ThemeColor: "#101010"},
		},
		Meta: page.Meta{Title: "Admin"},
	}
	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "admin.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render admin template: %v", err)
	}
	out := response.Body.String()
	if !strings.Contains(out, `data-goose-admin data-theme="gf-dark"`) {
		t.Fatalf("admin layout missing shared theme: %s", out)
	}
	if !strings.Contains(out, `name="theme-color" content="#101010"`) {
		t.Fatalf("admin layout missing shared theme color: %s", out)
	}
	if !strings.Contains(out, `id="goose-site-theme-link" rel="stylesheet" href="/site-theme.css?v=test"`) {
		t.Fatalf("admin layout missing shared theme stylesheet: %s", out)
	}
}

func TestTopicListPartialLocalized(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}
	// Populated list -> "replies"/"views" labels.
	var buf bytes.Buffer
	topic := page.TopicPayload{
		URL: "/t/1", Title: "Hello", Description: "Topic excerpt",
		Author:     page.TopicAuthorPayload{ID: 1, Username: "author", Nickname: "Author nickname"},
		Categories: []page.TopicCategoryPayload{{URL: "/c/general/1", Name: "General"}},
		ReplyCount: 3, ViewCount: 9, ActivityText: "now",
	}
	data := templateData{Lang: "en", Payload: page.Payload{Props: page.HomeProps{Topics: []page.TopicPayload{topic}}}}
	if err := reg.Execute(&buf, "home.gohtml", data); err != nil {
		t.Fatalf("render populated partial: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `rel="author">Author nickname</a>`) {
		t.Fatalf("partial should display the author nickname: %s", out)
	}
	if !strings.Contains(out, "replies") || !strings.Contains(out, "views") {
		t.Errorf("partial not localized to English: %q", out)
	}
	if !strings.Contains(out, `<section class="gf-crawler-topic-list"`) || !strings.Contains(out, `<ol class="gf-crawler-topic-items">`) || !strings.Contains(out, `<li class="gf-crawler-topic-row">`) {
		t.Errorf("partial should render a crawlable ordered topic list: %q", out)
	}
	for _, want := range []string{`class="gf-crawler-topic-list"`, `class="gf-crawler-topic-list-head"`, `class="gf-crawler-topic-items"`, `class="gf-crawler-topic-row"`, `class="gf-crawler-topic-main"`, `class="gf-crawler-topic-title"`, `class="gf-crawler-topic-meta"`, `class="gf-crawler-topic-excerpt"`, `class="gf-crawler-topic-number"`, `class="gf-crawler-topic-activity"`, `class="gf-crawler-visually-hidden"`} {
		if !strings.Contains(out, want) {
			t.Errorf("partial missing crawlable list class %s: %q", want, out)
		}
	}
	if !strings.Contains(out, "Activity") {
		t.Errorf("partial missing activity column: %q", out)
	}
	if hasHan(out) {
		t.Errorf("partial still contains Chinese: %q", out)
	}

	// Empty list -> localized "No topics yet." message.
	buf.Reset()
	data.Payload.Props = page.HomeProps{}
	if err := reg.Execute(&buf, "home.gohtml", data); err != nil {
		t.Fatalf("render empty partial: %v", err)
	}
	if empty := buf.String(); !strings.Contains(empty, "No topics yet") {
		t.Errorf("empty partial not localized: %q", empty)
	}
}

func TestTopicTemplateRendersPostStreamNoscript(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	payload := page.Payload{
		Props: page.TopicDetailProps{
			Topic: page.TopicDetailPayload{
				ID:          10,
				Title:       "Topic title",
				Description: "Topic excerpt",
				Author:      page.TopicAuthorPayload{ID: 1, Username: "author"},
				CreatedAt:   "2026-07-08 10:00:00",
				UpdatedAt:   "2026-07-08 10:00:00",
			},
			PostStream: page.PostWindowPayload{
				Posts: []page.PostPayload{
					{ID: 100, PostNo: 1, RenderedContent: "<p>first post</p>", Content: "first post", Author: page.TopicAuthorPayload{ID: 1, Username: "author"}, CreatedAt: "2026-07-08 10:00:00"},
					{ID: 101, PostNo: 2, RenderedContent: "<p><strong>reply body</strong></p>", Content: "**reply body**", Author: page.TopicAuthorPayload{ID: 2, Username: "replyer"}, CreatedAt: "2026-07-08 10:01:00"},
				},
			},
		},
		Meta: page.Meta{OpenGraph: &page.OpenGraphMeta{PublishedTime: "2026-07-08T10:00:00Z", ModifiedTime: "2026-07-08T10:05:00Z"}},
	}

	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "topic.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render topic template: %v", err)
	}
	out := response.Body.String()
	if !strings.Contains(out, `<time datetime="2026-07-08T10:00:00Z">`) || !strings.Contains(out, `<time datetime="2026-07-08T10:05:00Z">`) {
		t.Fatal("missing public topic timestamps")
	}
	if !strings.Contains(out, "<p>first post</p>") || !strings.Contains(out, "reply body") {
		t.Fatalf("topic noscript did not render post stream content: %s", out)
	}
	if !strings.Contains(out, "<strong>reply body</strong>") {
		t.Fatalf("topic noscript did not render reply HTML: %s", out)
	}
	for _, want := range []string{`class="gf-crawler-topic-page"`, `class="gf-crawler-post-list"`, `class="gf-crawler-post"`, `class="gf-crawler-post-meta"`, `class="gf-crawler-post-body"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("topic noscript missing crawler detail class %s: %s", want, out)
		}
	}
	if !strings.Contains(out, `href="/p/post/10">#1</a>`) || !strings.Contains(out, `href="/p/post/10/2">#2</a>`) {
		t.Fatalf("topic noscript should render first post and replies as posts with post numbers: %s", out)
	}

	// TopicDetail omits sharing metadata for unpublished and members-only topics.
	payload.Meta.OpenGraph = nil
	response = httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "topic.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render topic without OpenGraph: %v", err)
	}
	out = response.Body.String()
	if !strings.Contains(out, "<time>2026-07-08 10:00:00</time>") || !strings.Contains(out, "<strong>reply body</strong>") || !strings.Contains(out, "</html>") {
		t.Fatal("incomplete topic page without OpenGraph")
	}
}

func TestTopicTemplateRendersWithoutPostStream(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	payload := page.Payload{
		Props: page.TopicDetailProps{
			Topic: page.TopicDetailPayload{
				ID:          10,
				Title:       "Topic title",
				Description: "Topic excerpt",
				Author:      page.TopicAuthorPayload{ID: 1, Username: "author"},
				CreatedAt:   "2026-07-08 10:00:00",
				UpdatedAt:   "2026-07-08 10:00:00",
			},
			PostStream: page.PostWindowPayload{},
		},
		Meta: page.Meta{OpenGraph: &page.OpenGraphMeta{}},
	}

	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "topic.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render topic template without post stream: %v", err)
	}
	if out := response.Body.String(); !strings.Contains(out, "Topic title") {
		t.Fatalf("rendered topic without post stream missing title: %s", out)
	}
}

func TestNoscriptTemplatesRenderRepresentativePayloads(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	topic := page.TopicPayload{
		ID:           10,
		Title:        "Topic title",
		Description:  "Topic excerpt",
		URL:          "/p/post/10",
		Categories:   []page.TopicCategoryPayload{{ID: 3, Name: "General", URL: "/c/general/3"}},
		ReplyCount:   2,
		ViewCount:    9,
		ActivityText: "now",
	}
	pagination := page.PaginationPayload{Page: 1, NextPage: 2, HasNext: true, NextURL: "/?page=2"}
	layout := page.LayoutPayload{Site: page.SitePayload{Name: "GooseForum"}}

	cases := []struct {
		name     string
		template string
		payload  page.Payload
		want     string
	}{
		{
			name:     "home",
			template: "home.gohtml",
			payload:  page.Payload{Layout: layout, Props: page.HomeProps{Topics: []page.TopicPayload{topic}, Pagination: pagination}, Meta: page.Meta{Description: "Forum description"}},
			want:     "Topic title",
		},
		{
			name:     "category",
			template: "category.gohtml",
			payload: page.Payload{Props: page.CategoryPageProps{
				Category:   page.CategoryHeaderPayload{ID: 3, Name: "General", Description: "General discussion"},
				Topics:     []page.TopicPayload{topic},
				Pagination: pagination,
			}},
			want: "General discussion",
		},
		{
			name:     "links",
			template: "links.gohtml",
			payload: page.Payload{Props: page.LinksPageProps{
				TotalCount: 1,
				Groups: []page.LinkGroupPayload{{
					Name:  "Friends",
					Links: []page.FriendLinkPayload{{Name: "Example", Desc: "Example site", URL: "https://example.com"}},
				}},
			}},
			want: "Example site",
		},
		{
			name:     "sponsors",
			template: "sponsors.gohtml",
			payload: page.Payload{Props: page.SponsorsPageProps{Sections: []page.SponsorSectionPayload{{
				Label:    "Gold",
				Sponsors: []page.SponsorPayload{{Name: "Sponsor", Message: "Thanks", Link: "https://example.com"}},
			}}}},
			want: "Sponsor",
		},
		{
			name:     "user",
			template: "user.gohtml",
			payload: page.Payload{Props: page.UserProfileProps{
				User:       &vo.UserCard{UserId: 1, Username: "author", Nickname: "Author", AvatarUrl: "/avatar.png", Bio: "Bio", TopicCount: 1},
				Topics:     []page.TopicPayload{topic},
				Activities: []page.UserActivityPayload{{Label: "Posted", URL: "/p/post/10", ContentPreview: "Preview", CreatedAt: "2026-07-08 10:00:00"}},
			}},
			want: "Preview",
		},
		{
			name:     "error",
			template: "error.gohtml",
			payload:  page.Payload{Props: page.ErrorPageProps{Code: "404", Title: "Not found", MessageCode: "route.notFound"}},
			want:     "Not found",
		},
		{
			name:     "topic",
			template: "topic.gohtml",
			payload: page.Payload{
				Props: page.TopicDetailProps{
					Topic: page.TopicDetailPayload{ID: 10, Title: "Topic title", Description: "Topic excerpt", Author: page.TopicAuthorPayload{ID: 1, Username: "author"}, CreatedAt: "2026-07-08 10:00:00", UpdatedAt: "2026-07-08 10:00:00"},
					PostStream: page.PostWindowPayload{Posts: []page.PostPayload{
						{ID: 100, PostNo: 1, RenderedContent: "<p>first post</p>", Content: "first post", Author: page.TopicAuthorPayload{ID: 1, Username: "author"}, CreatedAt: "2026-07-08 10:00:00"},
						{ID: 101, PostNo: 2, Content: "reply body", Author: page.TopicAuthorPayload{ID: 2, Username: "replyer"}, CreatedAt: "2026-07-08 10:01:00"},
					}},
				},
				Meta: page.Meta{OpenGraph: &page.OpenGraphMeta{}},
			},
			want: "reply body",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			if err := renderHTML(reg, response, 200, tt.template, templateData{Payload: tt.payload, Lang: "en"}); err != nil {
				t.Fatalf("render %s: %v", tt.template, err)
			}
			if out := response.Body.String(); !strings.Contains(out, tt.want) {
				t.Fatalf("rendered %s missing %q: %s", tt.template, tt.want, out)
			}
		})
	}
}

func TestUserTemplateRendersCrawlerProfileStructure(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	payload := page.Payload{
		Props: page.UserProfileProps{
			User: &vo.UserCard{
				UserId:            1,
				Username:          "author",
				Nickname:          "Author",
				AvatarUrl:         "/avatar.png",
				Bio:               "User bio",
				TopicCount:        2,
				ReplyCount:        3,
				LikeReceivedCount: 4,
				FollowerCount:     5,
			},
			Topics:     []page.TopicPayload{{ID: 10, Title: "Topic title", URL: "/p/post/10", Description: "Topic excerpt"}},
			Activities: []page.UserActivityPayload{{Label: "Posted", URL: "/p/post/10", ContentPreview: "Preview", CreatedAt: "2026-07-08 10:00:00"}},
		},
	}

	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "user.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render user template: %v", err)
	}
	out := response.Body.String()
	for _, want := range []string{`class="gf-crawler-user-page"`, `class="gf-crawler-user-head"`, `class="gf-crawler-user-avatar"`, `class="gf-crawler-user-meta"`, `class="gf-crawler-user-stats"`, `class="gf-crawler-activity-list"`, `class="gf-crawler-activity"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("user noscript missing crawler profile class %s: %s", want, out)
		}
	}
	if !strings.Contains(out, "Author") || !strings.Contains(out, "@author") || !strings.Contains(out, "Preview") {
		t.Fatalf("user noscript missing profile content: %s", out)
	}
}

func TestListTemplatesRenderMetaPaginationLinks(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	topic := page.TopicPayload{ID: 10, Title: "Topic title", URL: "/p/post/10"}
	pagination := page.PaginationPayload{Page: 2, NextPage: 3, HasNext: true, NextURL: "/?page=3"}
	meta := page.Meta{PrevURL: "/?page=1", NextURL: "/?page=3"}

	cases := []struct {
		name     string
		template string
		payload  page.Payload
	}{
		{
			name:     "home",
			template: "home.gohtml",
			payload:  page.Payload{Props: page.HomeProps{Topics: []page.TopicPayload{topic}, Pagination: pagination}, Meta: meta},
		},
		{
			name:     "category",
			template: "category.gohtml",
			payload: page.Payload{Props: page.CategoryPageProps{
				Category:   page.CategoryHeaderPayload{ID: 3, Name: "General"},
				Topics:     []page.TopicPayload{topic},
				Pagination: pagination,
			}, Meta: meta},
		},
		{name: "members", template: "members.gohtml", payload: page.Payload{Props: page.MembersPageProps{}, Meta: meta}},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			if err := renderHTML(reg, response, 200, tt.template, templateData{Payload: tt.payload, Lang: "zh"}); err != nil {
				t.Fatalf("render %s: %v", tt.template, err)
			}
			out := response.Body.String()
			if !strings.Contains(out, `<nav aria-label="分页">`) || !strings.Contains(out, `href="/?page=1" rel="prev"`) || !strings.Contains(out, `href="/?page=3" rel="next"`) {
				t.Fatalf("rendered %s missing prev/next no-js links: %s", tt.template, out)
			}
		})
	}
}

func TestNoscriptLayoutRendersFooterHint(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	payload := page.Payload{
		Layout: page.LayoutPayload{Site: page.SitePayload{Name: "GooseForum"}},
		Props:  page.HomeProps{},
	}
	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "home.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render home template: %v", err)
	}
	out := response.Body.String()
	if !strings.Contains(out, `class="gf-crawler-footer"`) {
		t.Fatalf("noscript layout missing footer: %s", out)
	}
	head, _, _ := strings.Cut(out, "</head>")
	_, fallback, _ := strings.Cut(head, "<noscript>")
	fallback, _, _ = strings.Cut(fallback, "</noscript>")
	if !strings.Contains(fallback, `href="/static/css/noscript.css?v=`) || strings.Contains(out, ".gf-crawler-post-body img") {
		t.Fatal("expected external reader styles only in the noscript head")
	}
	assets, err := resource.GetStaticFS()
	if err != nil {
		t.Fatal(err)
	}
	css, err := fs.ReadFile(assets, "css/noscript.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{"gf-crawler-post-body img", "max-height: 560px", "@media (max-width: 700px)", "flex-wrap: wrap"} {
		if !bytes.Contains(css, []byte(rule)) {
			t.Errorf("missing reader style %q", rule)
		}
	}
	if !strings.Contains(out, `href="/"`) || !strings.Contains(out, "Back to home") {
		t.Fatalf("noscript footer missing home link: %s", out)
	}
	if !strings.Contains(out, "Enable JavaScript for the best experience") {
		t.Fatalf("noscript footer missing localized JavaScript hint: %s", out)
	}
}

func TestNoscriptLayoutRendersHeaderHomeLink(t *testing.T) {
	reg, err := pages.Parse(resource.GetTemplateFS())
	if err != nil {
		t.Fatalf("pages.Parse: %v", err)
	}

	payload := page.Payload{
		Layout: page.LayoutPayload{Site: page.SitePayload{Name: "GooseForum"}},
		Props:  page.HomeProps{},
	}
	response := httptest.NewRecorder()
	if err := renderHTML(reg, response, 200, "home.gohtml", templateData{Payload: payload, Lang: "en"}); err != nil {
		t.Fatalf("render home template: %v", err)
	}
	out := response.Body.String()
	if !strings.Contains(out, `class="gf-crawler-header"`) {
		t.Fatalf("noscript layout missing header: %s", out)
	}
	if !strings.Contains(out, `<a class="gf-crawler-home-link" href="/">GooseForum</a>`) {
		t.Fatalf("noscript header missing home link: %s", out)
	}
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
