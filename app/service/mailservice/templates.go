package mailservice

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"golang.org/x/net/html"
)

type definition struct {
	id, link, source string
	builtin          *template.Template
}

func definitions() []definition {
	return []definition{
		{"activation", "ActivationLink", emailTemplate, emailTmpl},
		{"passwordReset", "ResetLink", passwordResetTemplate, passwordResetTmpl},
		{"registrationInvitation", "InvitationLink", registrationInvitationTemplate, registrationInvitationTmpl},
		{"interaction", "UnsubscribeLink", interactionTemplate, interactionTmpl},
		{"interactionDigest", "UnsubscribeLink", digestTemplate, digestTmpl},
	}
}

func lookup(id string) (definition, error) {
	for _, d := range definitions() {
		if d.id == id {
			return d, nil
		}
	}
	return definition{}, errors.New("unknown email template")
}

func (d definition) key() string { return "template:email:" + d.id }

var expression = regexp.MustCompile(`(?s)\{\{.*?\}\}`)

func (d definition) expressions() []string {
	out := []string{"{{.SiteName}}", "{{.Lang}}", "{{." + d.link + "}}"}
	if d.id != "registrationInvitation" {
		out = append(out, "{{.Username}}")
	}
	if d.link == "UnsubscribeLink" {
		out = append(out, "{{.TotalCount}}", "{{.TopicCount}}", "{{.NotificationsLink}}", "{{.Count}}")
	}
	for _, s := range expression.FindAllString(d.source, -1) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (d definition) compile(source string) (*template.Template, error) {
	if len(source) > 60000 || !utf8.ValidString(source) {
		return nil, errors.New("expected UTF-8 HTML under 60 KB")
	}
	allowed := d.expressions()
	if d.link == "UnsubscribeLink" && strings.Count(source, "{{.UnsubscribeLink}}") != 1 {
		return nil, errors.New("include exactly one unsubscribe link")
	}
	if d.link == "UnsubscribeLink" && strings.Count(source, "{{range .Items}}") != 1 {
		return nil, errors.New("include one interaction list")
	}
	for _, idx := range expression.FindAllStringIndex(source, -1) {
		if !slices.Contains(allowed, source[idx[0]:idx[1]]) {
			return nil, fmt.Errorf("unsupported template expression at line %d", 1+strings.Count(source[:idx[0]], "\n"))
		}
	}
	return template.New(d.id).Option("missingkey=error").Parse(source)
}

func execute(t *template.Template, data map[string]any) (string, error) {
	var buf bytes.Buffer
	err := t.Execute(&buf, data)
	return buf.String(), err
}

func renderMail(id string, data map[string]any) (string, error) {
	d, err := lookup(id)
	if err != nil {
		return "", err
	}
	site := hotdataserve.GetSiteSettingsConfigCache()
	base := emailSiteBaseURL(site.SiteUrl)
	data["SiteURL"] = base
	data["SiteLogo"] = assetURL(base, site.SiteLogo)
	if _, ok := data["Subject"]; !ok {
		data["Subject"] = i18n.T(data["Lang"].(string), "email."+id+".subject")
	}
	override, err := pageConfig.ReadTemplate(d.key())
	if err == nil && override.Body != "" {
		var t *template.Template
		t, err = d.compile(override.Body)
		if err == nil {
			var body string
			body, err = execute(t, data)
			if err == nil {
				return body, nil
			}
		}
	}
	if err != nil {
		slog.Warn("using built-in email template", "template", id, "revision", override.Revision)
	}
	return execute(d.builtin, data)
}

type EmailTemplate struct {
	pageConfig.TemplateOverride
	ID          string   `json:"id"`
	Group       string   `json:"group"`
	Name        string   `json:"name"`
	Default     string   `json:"default"`
	Expressions []string `json:"expressions"`
}

func Templates(lang string) ([]EmailTemplate, error) {
	var out []EmailTemplate
	for _, d := range definitions() {
		v, err := pageConfig.ReadTemplate(d.key())
		if err != nil {
			return nil, err
		}
		out = append(out, EmailTemplate{v, d.id, "email", i18n.T(lang, "email."+d.id+".subject"), d.source, d.expressions()})
	}
	return out, nil
}

func PreviewTemplate(id, source, lang string) (string, error) {
	d, err := lookup(id)
	if err != nil {
		return "", err
	}
	if !slices.Contains(i18n.SupportedLocales, lang) {
		return "", errors.New("unsupported locale")
	}
	t, err := d.compile(source)
	if err != nil {
		return "", err
	}
	marker := rand.Text()
	sample := "https://example.invalid/action?token=" + marker
	data := map[string]any{"Lang": lang, "T": i18n.Func(lang), "SiteName": "Example Forum", "Username": "Alex", d.link: sample}
	data["SiteURL"] = "https://example.invalid"
	data["SiteLogo"] = ""
	data["Subject"] = i18n.T(lang, "email."+id+".subject")
	if d.link == "UnsubscribeLink" {
		items := previewItems(lang)
		if id == "interaction" {
			items = items[:1]
		}
		fillInteraction(data, lang, "https://example.invalid", items)
	}
	body, err := execute(t, data)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return "", err
	}
	found := false
	for n := range doc.Descendants() {
		if n.Type == html.TextNode && strings.Contains(n.Data, marker) && n.Parent.Data == "style" {
			return "", errors.New("action URL cannot appear in CSS")
		}
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "script", "iframe", "frame", "object", "embed", "base", "form", "svg", "math", "link", "template", "noscript", "input", "button", "textarea", "select":
			return "", fmt.Errorf("unsupported HTML element <%s>", n.Data)
		}
		for _, a := range n.Attr {
			if strings.HasPrefix(a.Key, "on") || a.Key == "http-equiv" || a.Key == "srcdoc" {
				return "", fmt.Errorf("unsupported HTML attribute %s", a.Key)
			}
			if a.Key == "href" || a.Key == "src" || a.Key == "background" {
				u, err := url.Parse(strings.TrimSpace(a.Val))
				if err != nil || (u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" && !(a.Key == "href" && u.Scheme == "mailto")) {
					return "", fmt.Errorf("unsupported URL in %s", a.Key)
				}
			}
			if strings.Contains(a.Val, marker) {
				if n.Data != "a" || a.Key != "href" || a.Val != sample {
					return "", errors.New("action URL must be a direct link")
				}
				for child := range n.Descendants() {
					if child.Type == html.TextNode && strings.TrimSpace(child.Data) != "" && visibleText(child) {
						found = true
						break
					}
				}
			}
		}
	}
	if !found || !strings.Contains(source, "{{."+d.link+"}}") {
		return "", fmt.Errorf("include a labelled link with href=\"{{.%s}}\"", d.link)
	}
	return body, nil
}

func visibleText(n *html.Node) bool {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if parent.Data == "head" || parent.Data == "style" {
			return false
		}
		for _, a := range parent.Attr {
			if a.Key == "hidden" {
				return false
			}
			if a.Key == "style" {
				style := strings.Join(strings.Fields(strings.ToLower(a.Val)), "")
				if strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
					return false
				}
			}
		}
	}
	return true
}

var ErrTemplateChanged = errors.New("template changed; reload before applying")

var ErrTemplateTooLarge = errors.New("template exceeds storage limit")

func SaveTemplate(id, source string, reset bool, revision, user uint64) (pageConfig.TemplateOverride, error) {
	d, err := lookup(id)
	if err != nil {
		return pageConfig.TemplateOverride{}, err
	}
	if reset {
		source = ""
	} else {
		if _, err = PreviewTemplate(id, source, i18n.Fallback); err != nil {
			return pageConfig.TemplateOverride{}, err
		}
	}
	next := pageConfig.TemplateOverride{Body: source, Revision: revision + 1, UpdatedAt: time.Now().Unix(), UpdatedBy: user}
	encoded, err := json.Marshal(next)
	if err != nil || len(encoded) > 65535 {
		return pageConfig.TemplateOverride{}, ErrTemplateTooLarge
	}
	saved, changed, err := pageConfig.EditConfig(d.key(), pageConfig.TemplateOverride{}, func(v *pageConfig.TemplateOverride) bool {
		if v.Revision != revision {
			return false
		}
		*v = next
		return true
	})
	if err == nil && !changed {
		return pageConfig.TemplateOverride{}, ErrTemplateChanged
	}
	return saved, err
}

func TestTemplate(id, source, lang, to string) error {
	body, err := PreviewTemplate(id, source, lang)
	if err != nil {
		return err
	}
	if err = CheckConfigured(); err != nil {
		return err
	}
	return sendTemplatedEmail(id, to, "Alex", "[TEST] "+i18n.T(lang, "email."+id+".subject"), body)
}
