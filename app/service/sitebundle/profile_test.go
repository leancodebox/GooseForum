package sitebundle

import (
	"archive/zip"
	"bytes"
	"errors"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"testing"
)

func TestProfilePublishing(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}, &themecatalog.Profile{}, &themecatalog.Plugins{}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range map[string]string{
		"theme.json":     `{"format":1,"id":"magazine","version":"1.0.0","name":"Test","pageMajor":1,"entry":"assets/main.js","fields":[{"key":"columns","type":"number","label":"Columns","min":1,"max":4,"required":true}]}`,
		"assets/main.js": "export default 1",
	} {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	m := Manager{dir: t.TempDir()}
	other := Manager{dir: t.TempDir()}
	for _, node := range []*Manager{&m, &other} {
		s := &snapshot{Catalog: Catalog{Active: Builtin}}
		if _, err := node.install(s, bytes.NewReader(buf.Bytes())); err != nil {
			t.Fatal(err)
		}
		node.live.Store(s)
	}
	d := m.Overview().Packages[0].Digest
	t.Cleanup(func() {
		db.Delete(&themecatalog.Entity{}, 1)
		db.Where("digest = ?", profileKey("magazine")).Delete(&themecatalog.Profile{})
	})
	ctx := t.Context()
	commit := func(action, digest string, values Values) {
		t.Helper()
		if err := m.commit(ctx, 0, m.Overview().Generation, action, digest, nil, values, nil); err != nil {
			t.Fatal(err)
		}
	}
	if !m.Overview().Packages[0].NeedsSetup || !errors.Is(m.commit(ctx, 0, 0, "activate", d, nil, nil, nil), ErrInvalid) {
		t.Fatal("missing required value")
	}
	commit("save", d, Values{"columns": 2.0})
	if m.Overview().Revision != 0 || m.Overview().Packages[0].NeedsSetup {
		t.Fatal("draft published or still blocked")
	}
	commit("activate", d, nil)
	if err := other.reload(ctx); err != nil {
		t.Fatal(err)
	}
	old := m.Current()
	commit("save", d, Values{"columns": 3.0})
	unready := func(uint64, string, bool, []string) bool { return false }
	if err := other.commit(ctx, 0, 2, "save", d, nil, Values{"columns": 4.0}, unready); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatalf("stale profile masked by peer readiness: %v", err)
	}
	if err := other.commit(ctx, 0, 2, "save", d, nil, Values{"columns": 3.0}, nil); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatalf("stale no-op: %v", err)
	}
	if err := other.commit(ctx, 0, 2, "save", d, nil, Values{"columns": 4.0}, nil); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatalf("obsolete writer: %v", err)
	}
	if err := other.reload(ctx); err != nil {
		t.Fatal(err)
	}
	if string(old.Settings) != `{"columns":2}` || string(other.Current().Settings) != `{"columns":3}` || other.Status().SettingsHash != m.Overview().SettingsHash {
		t.Fatal("inconsistent live snapshot")
	}
	commit("save", d, Values{"columns": 3.0})
	if m.Overview().Generation != 3 {
		t.Fatal("duplicate save")
	}
	commit("activate", Builtin, nil)
	commit("activate", d, nil)
	if err := other.reload(ctx); err != nil || string(other.Current().Settings) != `{"columns":3}` {
		t.Fatalf("switch back: %v", err)
	}
	if err := db.Where("digest = ?", profileKey("magazine")).Delete(&themecatalog.Profile{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := other.reload(ctx); err != nil || other.Status().Error != "settings" || other.Current() == nil {
		t.Fatal("last known good snapshot not retained")
	}
}

func TestSharedProfileSwitch(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}, &themecatalog.Profile{}, &themecatalog.Plugins{}); err != nil {
		t.Fatal(err)
	}
	m := Manager{dir: t.TempDir()}
	s := &snapshot{Catalog: Catalog{Active: Builtin}}
	var versions []*Bundle
	for i, version := range []string{"1.0.0", "2.0.0"} {
		fieldType := []string{"text", "number"}[i]
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for name, data := range map[string]string{
			"theme.json":     `{"format":1,"id":"shared-test","version":"` + version + `","name":"Test","pageMajor":1,"entry":"assets/main.js","fields":[{"key":"title","type":"text","label":"Title","required":true},{"key":"extra","type":"` + fieldType + `","label":"Extra"}]}`,
			"assets/main.js": "export default 1",
		} {
			f, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		b, err := m.install(s, bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		versions = append(versions, b)
	}
	a, b := versions[0], versions[1]
	t.Cleanup(func() {
		db.Delete(&themecatalog.Entity{}, 1)
		db.Where("digest IN ?", []string{a.Digest, b.Digest, profileKey(a.ID)}).Delete(&themecatalog.Profile{})
	})
	if err := db.Create(&[]themecatalog.Profile{{Digest: a.Digest, ValuesJSON: `{"extra":7,"title":"active"}`}, {Digest: b.Digest, ValuesJSON: `{"title":"old"}`}}).Error; err != nil {
		t.Fatal(err)
	}
	m.live.Store(s)
	for _, digest := range []string{a.Digest, b.Digest} {
		if err := m.commit(t.Context(), 0, m.Overview().Generation, "activate", digest, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	other := Manager{dir: m.dir}
	if err := other.reload(t.Context()); err != nil || other.Current() == nil || string(other.Current().Settings) != `{"extra":7,"title":"active"}` {
		t.Fatalf("shared profile: %v %+v", err, other.Status())
	}
	if err := m.commit(t.Context(), 0, m.Overview().Generation, "save", a.Digest, nil, Values{"title": "changed"}, nil); err != nil || m.Overview().Active != b.Digest || string(m.Current().Settings) != `{"extra":7,"title":"changed"}` {
		t.Fatalf("editing another version changed hidden settings or switched themes: %v", err)
	}
	if err := m.commit(t.Context(), 0, m.Overview().Generation, "activate", Builtin, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	// A newly installed sibling starts out missing its required title.
	pending := *m.live.Load()
	pending.Packages = append([]Package(nil), pending.Packages...)
	pending.Packages[0].NeedsSetup = true
	m.live.Store(&pending)
	if err := m.commit(t.Context(), 0, m.Overview().Generation, "save", b.Digest, nil, Values{"title": "updated", "extra": 8.0}, nil); err != nil {
		t.Fatal(err)
	}
	if m.Overview().Packages[0].NeedsSetup {
		t.Fatal("shared required field should allow activation")
	}
}

func TestFieldContract(t *testing.T) {
	next := []Field{{Key: "show", Type: "switch"}, {Key: "color", Type: "color"}, {Key: "caption", Type: "number"}}
	copied := compatibleValues(next, Values{"show": false, "color": "broken", "caption": "1"})
	if len(copied) != 1 || copied["show"] != false {
		t.Fatalf("copied incompatible values: %v", copied)
	}
	fields, ok := parseFields([]byte(`{"fields":[
 {"key":"caption","label":"Text","type":"textarea","default":"a"},
 {"key":"visible","label":"Show","type":"switch","default":true},
 {"key":"color","label":"Color","type":"color","default":"#Aa0000"},
 {"key":"mode","label":"Mode","type":"select","options":[{"value":"wide","label":"Wide"}]},
 {"key":"slides","label":"Slides","type":"list","fields":[{"key":"title","type":"text","label":"Title","required":true,"maxLength":2},{"key":"cover","type":"image","label":"Cover"}]}
 ]}`))
	if !ok {
		t.Fatal("valid schema rejected")
	}
	got, err := settings(fields, Values{"caption": nil, "visible": false, "slides": []any{Values{"title": "标题"}}})
	if err != nil || got != `{"color":"#aa0000","slides":[{"title":"标题"}],"visible":false}` {
		t.Fatalf("%s %v", got, err)
	}
	for _, v := range []Values{{"unknown": true}, {"mode": "bad"}, {"slides": []any{Values{}}}, {"slides": []any{Values{"title": "x", "cover": "../img"}}}, {"visible": "true"}} {
		if _, err = settings(fields, v); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted %v", v)
		}
	}
	for _, s := range []string{`{"fields":[],"fields":[]}`, `{"fields":[{"key":"a","type":"text","label":"a"},{"key":"a","type":"text","label":"a"}]}`, `{"fields":[{"key":"a","label":"A","type":"switch","default":"false"}]}`} {
		if _, ok := parseFields([]byte(s)); ok {
			t.Fatal(s)
		}
	}
}
