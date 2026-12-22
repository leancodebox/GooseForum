package oneboxservice

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/outbound"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const marker = `<p data-onebox="1">`

type policy struct {
	pageConfig.OneboxSettings
	site   string
	origin string
}

func settings() policy {
	p := policy{OneboxSettings: hotdataserve.GetPostingSettingsConfigCache().Onebox}
	if u, err := url.Parse(hotdataserve.GetSiteSettingsConfigCache().SiteUrl); err == nil {
		p.site = strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		p.origin = strings.ToLower(u.Scheme + "://" + u.Host)
	}
	return p
}

func (p policy) active() bool {
	return p.Enabled && (p.AllowAll || len(p.Domains) > 0)
}

func (p policy) limit() int {
	if p.MaxPerPost <= 0 {
		return 5
	}
	return min(p.MaxPerPost, pageConfig.MaxOneboxPerPost)
}

func (p policy) target(raw string) *url.URL {
	u, err := outbound.Parse(raw)
	if err != nil || !p.Enabled || u.Scheme != "https" || !strings.HasPrefix(raw, "https://") || u.RawQuery != "" || u.ForceQuery || (u.Port() != "" && u.Port() != "443") {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == p.site || net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") {
		return nil
	}
	if outbound.Allowed(u, p.BlockedDomains) || (!p.AllowAll && !outbound.Allowed(u, p.Domains)) {
		return nil
	}
	u.Host = host
	u.Fragment, u.RawFragment = "", ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u
}

// Only strip attribution parameters from the author's page URL. Redirects,
// covers and oEmbed endpoints still use their own strict request policies.
func (p policy) pageTarget(raw string) *url.URL {
	u, err := outbound.Parse(raw)
	if err != nil {
		return nil
	}
	if u.RawQuery != "" {
		params, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(params) == 0 {
			return nil
		}
		for name := range params {
			switch strings.ToLower(name) {
			case "spm_id_from", "spm", "utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "utm_id", "gclid", "fbclid":
			default:
				return nil
			}
		}
		u.RawQuery = ""
	}
	return p.target(u.String())
}

func public(topic *topics.Entity) bool {
	if !topic.IsPublished() || !approved(topic.ModerationStatus) {
		return false
	}
	guest, err := accesscontrol.Resolve(0)
	return err == nil && guest.CanReadCategory(topic.MainCategoryId)
}
func approved(status string) bool { return status == "" || status == "none" || status == "approved" }

type candidate struct {
	address   *url.URL
	key       string
	anchor    *html.Node
	topicID   uint64
	failure   string
	inline    bool
	canInline bool
	limit     int
}

func (p policy) localTopic(raw string) (*url.URL, uint64) {
	if !p.Enabled || p.site == "" {
		return nil, 0
	}
	u, err := outbound.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme+"://"+u.Host, p.origin) || !strings.HasPrefix(u.Path, "/p/post/") {
		return nil, 0
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/p/post/"), "/"), "/")
	if len(parts) > 2 {
		return nil, 0
	}
	if len(parts) == 2 {
		if _, err := strconv.ParseUint(parts[1], 10, 64); err != nil {
			return nil, 0
		}
	}
	id, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || id == 0 {
		return nil, 0
	}
	return u, id
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func (p policy) parse(body string) ([]*html.Node, []candidate) {
	return p.parseBody(body, nil)
}

func (p policy) parseBody(body string, rejected func(*html.Node, string)) ([]*html.Node, []candidate) {
	nodes, err := html.ParseFragment(strings.NewReader(body), &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"})
	if err != nil {
		return nil, nil
	}
	seen := make(map[string]bool)
	var links []candidate
	for _, n := range nodes {
		if n.DataAtom != atom.P || attr(n, "data-onebox") != "1" {
			continue
		}
		for a := n.FirstChild; a != nil; a = a.NextSibling {
			if a.DataAtom != atom.A || a.FirstChild == nil || a.FirstChild.Type != html.TextNode {
				continue
			}
			mode := attr(a, "data-onebox-mode")
			// Legacy marked paragraphs contain exactly one bare anchor.
			if mode == "" && n.FirstChild == n.LastChild {
				mode = "card"
			}
			inline := mode == "inline"
			if inline {
				if p.InlineTitles != nil && !*p.InlineTitles {
					continue
				}
			} else if mode != "card" || (p.Cards != nil && !*p.Cards) {
				continue
			}
			raw := a.FirstChild.Data
			if attr(a, "href") != outbound.Link(raw) {
				continue
			}
			u, topicID := p.localTopic(raw)
			if u == nil {
				u = p.pageTarget(raw)
			}
			if u == nil {
				if !inline && rejected != nil {
					rejected(a, raw)
				}
				continue
			}
			if inline && (u.Path == "" || u.Path == "/") {
				continue
			}
			key := fmt.Sprintf("%x", sha256.Sum256([]byte(u.String())))
			if seen[key] {
				continue
			}
			seen[key] = true
			canInline := (p.InlineTitles == nil || *p.InlineTitles) && u.Path != "" && u.Path != "/"
			links = append(links, candidate{address: u, key: key, anchor: a, topicID: topicID, inline: inline, canInline: canInline, limit: p.limit()})
			if len(links) == p.limit() {
				return nodes, links
			}
		}
	}
	return nodes, links
}

// CandidateKeys is used only to match already stored snapshots, never to fetch URLs.
func CandidateKeys(body string, domains []string) []string {
	p := policy{OneboxSettings: pageConfig.OneboxSettings{Enabled: true, Domains: domains}}
	return p.candidateKeys(body)
}

func (p policy) candidateKeys(body string) []string {
	if !strings.Contains(body, marker) {
		return nil
	}
	_, links := p.parse(body)
	var keys []string
	for _, link := range links {
		keys = append(keys, link.key)
	}
	return keys
}

func find(rows []posts.LinkPreview, key string) posts.LinkPreview {
	for _, row := range rows {
		if row.URLHash == key {
			return row
		}
	}
	return posts.LinkPreview{}
}

// Retain removes snapshots when the corresponding standalone link is edited out.
func Retain(post *posts.Entity) {
	if len(post.LinkPreviews) == 0 {
		return
	}
	var kept []posts.LinkPreview
	p := settings()
	p.Enabled = true // Turning off display should not erase unchanged snapshots.
	for _, key := range p.candidateKeys(post.RenderedHTML) {
		if row := find(post.LinkPreviews, key); row.Title != "" {
			kept = append(kept, row)
		}
	}
	post.LinkPreviews = kept
}

func localRows(reader uint64, links []candidate) []posts.LinkPreview {
	var ids []uint64
	for _, l := range links {
		if l.topicID != 0 {
			ids = append(ids, l.topicID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	access, err := accesscontrol.Resolve(reader)
	if err != nil {
		return nil
	}
	byID := topics.GetMapByIds(ids)
	var rows []posts.LinkPreview
	for _, link := range links {
		target, ok := byID[link.topicID]
		if ok && target.IsPublished() && approved(target.ModerationStatus) && access.CanReadCategory(target.MainCategoryId) {
			rows = append(rows, posts.LinkPreview{URLHash: link.key, Title: target.Title, Description: target.Excerpt})
		}
	}
	return rows
}

// Resolve local targets in one batch; their visibility can change after publication.
func Renderer(topic *topics.Entity, window []*posts.Entity, reader uint64) func(*posts.Entity) string {
	var p policy
	var checked bool
	var local []posts.LinkPreview
	return func(post *posts.Entity) string {
		if !strings.Contains(post.RenderedHTML, marker) || post.ProcessStatus != 0 || !approved(post.ModerationStatus) {
			return post.RenderedHTML
		}
		if !checked {
			p = settings()
			p.Enabled = p.Enabled && public(topic)
			if p.Enabled && p.site != "" {
				var links []candidate
				for _, item := range window {
					if item == nil || item.ProcessStatus != 0 || !approved(item.ModerationStatus) || !strings.Contains(item.RenderedHTML, marker) || !strings.Contains(item.RenderedHTML, "/p/post/") {
						continue
					}
					_, found := p.parse(item.RenderedHTML)
					links = append(links, found...)
				}
				local = localRows(reader, links)
			}
			checked = true
		}
		if !p.Enabled || len(post.LinkPreviews)+len(local) == 0 {
			return post.RenderedHTML
		}
		nodes, links := p.parse(post.RenderedHTML)
		return render(post.RenderedHTML, nodes, links, post.LinkPreviews, local, false)
	}
}

func (p policy) expand(body string, previews []posts.LinkPreview) string {
	nodes, links := p.parse(body)
	return render(body, nodes, links, previews, nil, false)
}

// EditorCards never fetches. The publish page has already loaded both records.
func EditorCards(topic *topics.Entity, post *posts.Entity, reader uint64) string {
	if !strings.Contains(post.RenderedHTML, marker) || post.ProcessStatus != 0 || !approved(post.ModerationStatus) || !public(topic) {
		return ""
	}
	p := settings()
	if !p.Enabled {
		return ""
	}
	_, links := p.parse(post.RenderedHTML)
	return render("", nil, links, post.LinkPreviews, localRows(reader, links), true)
}

// Never accept titles, HTML or cover paths from an editing client.
func (p policy) editBase(userID, postID uint64) (map[string]posts.LinkPreview, bool) {
	post := posts.Get(postID)
	if post.Id == 0 || post.UserId != userID || post.ProcessStatus != 0 {
		return nil, false
	}
	topic := topics.Get(post.TopicId)
	reader, err := accesscontrol.Resolve(userID)
	if topic.Id == 0 || err != nil || !reader.CanReadCategory(topic.MainCategoryId) {
		return nil, false
	}
	base := make(map[string]posts.LinkPreview)
	// Historical links without a snapshot are not a request to backfill one.
	original := markdown2html.PostMarkdownToHTMLVersion(post.Content, post.SourceVersion)
	_, links := p.parse(original)
	visible := approved(post.ModerationStatus) && public(&topic)
	for _, link := range links {
		if link.topicID == 0 {
			var row posts.LinkPreview
			if visible {
				row = find(post.LinkPreviews, link.key)
			}
			base[link.key] = row
		}
	}
	return base, true
}

func Preview(ctx context.Context, userID uint64, body string, cardsOnly bool, lang string, editPostID uint64) string {
	fallback := body
	if cardsOnly {
		fallback = ""
	}
	if userID == 0 || !strings.Contains(body, marker) {
		return fallback
	}
	p := settings()
	if !p.Enabled {
		return fallback
	}
	var notices []candidate
	nodes, links := p.parseBody(body, func(a *html.Node, raw string) {
		if len(notices) >= p.limit() {
			return
		}
		u, err := outbound.Parse(raw)
		if err != nil {
			return
		}
		reason := "oneboxPolicy"
		if u.RawQuery != "" {
			reason = "oneboxQuery"
		}
		notices = append(notices, candidate{anchor: a, address: u, failure: i18n.T(lang, reason)})
	})
	var base map[string]posts.LinkPreview
	if editPostID != 0 && len(links) > 0 {
		var ok bool
		base, ok = p.editBase(userID, editPostID)
		if !ok {
			return fallback
		}
	}
	var rows []posts.LinkPreview
	for i, link := range links {
		// An in-flight capture may be shared with publication. Stop before
		// starting the next URL if the editor abandoned this request.
		if ctx.Err() != nil {
			return fallback
		}
		if link.topicID != 0 {
			continue
		}
		if row, exists := base[link.key]; exists && (!row.InlineOnly || link.inline) {
			if row.Title != "" {
				rows = append(rows, row)
			}
			continue
		}
		draft := capture(userID, link)
		row := draft.row
		if row.Title == "" {
			if !link.inline {
				links[i].failure = i18n.T(lang, draft.failure)
			}
			continue
		}
		if !link.inline && len(draft.cover) > 0 {
			row.Cover = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(draft.cover)
		}
		rows = append(rows, row)
	}
	return render(fallback, nodes, append(links, notices...), rows, localRows(userID, links), cardsOnly)
}

// Bilibili's description includes counters, the author bio and unrelated
// recommendations. Only use the author field when its boundaries are clear.
func videoSummary(row posts.LinkPreview) posts.LinkPreview {
	title := strings.TrimSpace(strings.TrimSuffix(row.Title, "_哔哩哔哩_bilibili"))
	if title != "" {
		row.Title = title
	}
	if _, rest, found := strings.Cut(row.Description, "视频作者 "); found {
		author, _, ok := strings.Cut(rest, ", 作者简介")
		if !ok {
			author, _, ok = strings.Cut(rest, "，作者简介")
		}
		if ok && strings.TrimSpace(author) != "" {
			row.Description = strings.TrimSpace(author) + " · 视频"
			return row
		}
	}
	if strings.Contains(row.Description, "视频播放量") || strings.Contains(row.Description, "作者简介") {
		row.Description = ""
	}
	return row
}

func render(body string, nodes []*html.Node, links []candidate, previews, local []posts.LinkPreview, cardsOnly bool) string {
	if cardsOnly {
		nodes = nil
	}
	changed := false
	for _, link := range links {
		row := find(previews, link.key)
		if link.topicID != 0 {
			row = find(local, link.key)
		}
		if link.failure != "" {
			changed = true
			notice := &html.Node{Type: html.ElementNode, Data: "span", Attr: []html.Attribute{{Key: "class", Val: "onebox-notice"}, {Key: "role", Val: "status"}}}
			notice.AppendChild(&html.Node{Type: html.TextNode, Data: link.address.Hostname() + ": " + link.failure})
			if cardsOnly {
				nodes = append(nodes, notice)
			} else {
				link.anchor.Parent.AppendChild(notice)
			}
			continue
		}
		if row.Title == "" {
			continue
		}
		changed = true
		a := link.anchor
		source := a.FirstChild.Data
		if cardsOnly {
			wrap := &html.Node{Type: html.ElementNode, Data: "p", Attr: []html.Attribute{
				{Key: "data-onebox", Val: "1"}, {Key: "data-onebox-source", Val: a.FirstChild.Data},
			}}
			a.Parent.RemoveChild(a)
			wrap.AppendChild(a)
			nodes = append(nodes, wrap)
		}
		class := "onebox"
		if link.inline {
			class = "onebox-inline"
		}
		host := link.address.Hostname()
		if link.topicID != 0 {
			class += " onebox-topic"
			a.Attr = []html.Attribute{{Key: "href", Val: link.address.RequestURI()}}
			host = fmt.Sprintf("%s · #%d", host, link.topicID)
		} else if (host == "www.bilibili.com" || host == "bilibili.com" || host == "m.bilibili.com") && strings.HasPrefix(link.address.Path, "/video/") {
			row = videoSummary(row)
		} else if host == "github.com" {
			parts := strings.Split(strings.Trim(link.address.Path, "/"), "/")
			if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
				a.Attr = append(a.Attr, html.Attribute{Key: "data-provider", Val: "github"})
				host = "GitHub · " + strings.Join(parts, "/")
				row.Title = strings.TrimSpace(strings.TrimPrefix(row.Title, "GitHub - "+strings.Join(parts, "/")+": "))
				if row.Title == "" {
					row.Title = strings.Join(parts, "/")
				}
			}
		}
		a.Attr = append(a.Attr, html.Attribute{Key: "class", Val: class})
		a.Attr = append(a.Attr, html.Attribute{Key: "data-onebox-limit", Val: strconv.Itoa(link.limit)})
		if !link.inline && link.canInline {
			a.Attr = append(a.Attr, html.Attribute{Key: "data-onebox-inline", Val: "1"})
		}
		if !cardsOnly {
			a.Attr = append(a.Attr, html.Attribute{Key: "data-onebox-source", Val: source})
		}
		a.RemoveChild(a.FirstChild)
		if link.inline {
			a.AppendChild(&html.Node{Type: html.TextNode, Data: row.Title})
			continue
		}
		if row.Cover != "" {
			a.AppendChild(&html.Node{Type: html.ElementNode, Data: "img", DataAtom: atom.Img, Attr: []html.Attribute{
				{Key: "class", Val: "onebox-cover"}, {Key: "src", Val: row.Cover}, {Key: "loading", Val: "lazy"}, {Key: "alt", Val: ""},
			}})
		}
		content := &html.Node{Type: html.ElementNode, Data: "span", Attr: []html.Attribute{{Key: "class", Val: "onebox-content"}}}
		a.AppendChild(content)
		for _, field := range []struct{ class, text string }{{"host", host}, {"title", row.Title}, {"description", row.Description}} {
			if field.text == "" {
				continue
			}
			span := &html.Node{Type: html.ElementNode, Data: "span", Attr: []html.Attribute{{Key: "class", Val: "onebox-" + field.class}, {Key: "dir", Val: "auto"}}}
			span.AppendChild(&html.Node{Type: html.TextNode, Data: field.text})
			content.AppendChild(span)
		}
	}

	if !changed {
		return body
	}
	var buf strings.Builder
	for _, n := range nodes {
		if err := html.Render(&buf, n); err != nil {
			return body
		}
	}
	return buf.String()
}
