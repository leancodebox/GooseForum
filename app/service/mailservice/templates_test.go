package mailservice

import (
	"errors"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

func TestInteractionPreviewLinks(t *testing.T) {
	body, err := PreviewTemplate("interaction", interactionTemplate, "en")
	if err != nil || !strings.Contains(body, "/p/post/1/2") || strings.Contains(body, "/p/post/2/3") || !strings.Contains(body, "Unsubscribe") {
		t.Fatalf("preview: %v %s", err, body)
	}
	body, err = PreviewTemplate("interactionDigest", digestTemplate, "zh")
	if err != nil || !strings.Contains(body, "2 个讨论有 4 条新互动") || !strings.Contains(body, "/p/post/2/3") {
		t.Fatalf("digest: %v %s", err, body)
	}
	missing := strings.ReplaceAll(interactionTemplate, "{{.UnsubscribeLink}}", "{{.SettingsLink}}")
	if _, err := PreviewTemplate("interaction", interactionTemplate+"<p>{{.UnsubscribeLink}}</p>", "en"); err == nil {
		t.Fatal("unsubscribe token outside the link accepted")
	}
	if _, err := PreviewTemplate("interaction", missing, "en"); err == nil {
		t.Fatal("missing unsubscribe link accepted")
	}
}

func TestPreviewEmbeddedTemplates(t *testing.T) {
	for _, d := range definitions() {
		for _, lang := range i18n.SupportedLocales {
			body, err := PreviewTemplate(d.id, d.source, lang)
			if err != nil || !strings.Contains(body, "example.invalid") {
				t.Errorf("%s/%s: %v", d.id, lang, err)
			}
		}
	}
}

func TestPreviewRejectsInvalidContent(t *testing.T) {
	const link = `<a href="{{.ActivationLink}}">Activate</a>`
	for _, source := range []string{
		`<p>{{.ActivationLink}}</p>`, `<a hidden href="{{.ActivationLink}}">Activate</a>`,
		link + `{{call .T "admin.secret"}}`, link + `{{.ResetLink}}`, link + `<form></form>`, link + `<a href="javascript:void(0)">click</a>`,
		link + `<img src="https://example.invalid/?x={{.ActivationLink}}">`,
		link + `<style>body{background:url({{.ActivationLink}})}</style>`,
	} {
		if _, err := PreviewTemplate("activation", source, "en"); err == nil {
			t.Errorf("accepted %s", source)
		}
	}
}

func TestApplyResetAndFallback(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	d, _ := lookup("activation")
	initial := pageConfig.GetByPageType(d.key())
	t.Cleanup(func() {
		if initial.Id == 0 {
			db.Where("page_type = ?", d.key()).Delete(&pageConfig.Entity{})
		} else {
			_ = pageConfig.SaveConfig(d.key(), initial.Config)
		}
	})
	if err := db.Where("page_type = ?", d.key()).Delete(&pageConfig.Entity{}).Error; err != nil {
		t.Fatal(err)
	}
	source := `<a href="{{.ActivationLink}}">Custom template</a>`
	if _, err := SaveTemplate(d.id, source, false, 0, 42); err != nil {
		t.Fatal(err)
	}
	body, err := generateActivationEmailBody("Alex", "live-token", "en")
	if err != nil || !strings.Contains(body, "Custom template") || !strings.Contains(body, "live-token") {
		t.Fatal(body, err)
	}
	if _, err := SaveTemplate(d.id, "", true, 0, 42); !errors.Is(err, ErrTemplateChanged) {
		t.Fatal("stale reset", err)
	}
	if _, err := SaveTemplate(d.id, "", true, 1, 42); err != nil {
		t.Fatal(err)
	}
	state, err := pageConfig.ReadTemplate(d.key())
	if err != nil || state.Revision != 2 || state.Body != "" {
		t.Fatal(state, err)
	}
	if err := pageConfig.SaveConfig(d.key(), `{"body":"{{.Invalid}}"}`); err != nil {
		t.Fatal(err)
	}
	body, err = generateActivationEmailBody("Alex", "live-token", "en")
	if err != nil || !strings.Contains(body, "Welcome to") || !strings.Contains(body, "live-token") {
		t.Fatal(body, err)
	}
}
