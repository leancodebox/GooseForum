package sitebundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

func TestPluginContract(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range map[string]string{"plugin.json": `{"format":1,"name":"Notice","id":"notice","version":"1.0.0","theme":"demo","slot":"sidebar","contract":1,"entry":"assets/main.js","fields":[{"key":"message","label":"Message","type":"text","required":true}]}`, "assets/main.js": "export default 1"} {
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
	p, err := inspectPlugin(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = inspectPlugin([]byte("bad")); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid archive")
	}
	b := &Bundle{Manifest: Manifest{ID: "other"}, Digest: "theme-a"}
	store := pluginStore{Configs: map[string]PluginConfig{b.Digest: {map[string]Values{}, map[string]Binding{}}}}
	if store.install(b, p) == nil {
		t.Fatal("wrong theme")
	}
	b.ID = p.Theme
	if err = store.install(b, p); err != nil {
		t.Fatal(err)
	}
	e := PluginEdit{Plugin: p.Digest, Enabled: true, Values: Values{}, SlotValues: Values{}}
	if store.edit(b, e) == nil {
		t.Fatal("missing slot")
	}
	b.Slots = []Slot{{ID: p.Slot, Contract: 2}}
	e.Values["message"] = "ok"
	if store.edit(b, e) == nil {
		t.Fatal("contract mismatch")
	}
	b.Slots[0].Contract = 1
	delete(e.Values, "message")
	if store.edit(b, e) == nil {
		t.Fatal("missing required value")
	}
	e.Values["message"] = "ok"
	if err = store.edit(b, e); err != nil {
		t.Fatal(err)
	}
	if !store.Configs[b.Digest].Bindings[p.Digest].Enabled || store.Configs["theme-b"].Bindings[p.Digest].Enabled {
		t.Fatal("binding isolation")
	}
	other := p
	other.Digest = "different"
	if !errors.Is(store.install(b, other), themecatalog.ErrConflict) {
		t.Fatal("conflicting version")
	}
	other.Version = "2.0.0"
	if err = store.install(b, other); err != nil {
		t.Fatal(err)
	}
	e.Plugin = other.Digest
	if store.edit(b, e) == nil {
		t.Fatal("occupied slot")
	}
}

func TestChangeCheckWithoutEnabledPlugins(t *testing.T) {
	b := &Bundle{Digest: "simple", Settings: json.RawMessage(`{"sidebar":true}`), PublishedSlots: json.RawMessage("")}
	for _, check := range []ChangeCheck{
		{Before: preview(nil), After: preview(b)},
		{Before: preview(b), After: preview(nil)},
	} {
		data, err := json.Marshal(check)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Count(data, []byte(`"slots":null`)) != 2 {
			t.Fatalf("expected null slots in both previews: %s", data)
		}
	}
}

func TestExamplePlugin(t *testing.T) {
	dir := "../../../resource/dist/"
	if os.Getenv("TEST_THEME_ZIPS") == "" {
		t.Skip("run pnpm build:theme and set TEST_THEME_ZIPS=1")
	}
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}, &themecatalog.Plugins{}, &themecatalog.Profile{}, &themecatalog.Release{}); err != nil {
		t.Fatal(err)
	}
	m := Manager{dir: t.TempDir()}
	s := &snapshot{Catalog: Catalog{Active: Builtin}}
	f, err := os.Open(dir + "official-site.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m.live.Store(s)
	themeBytes, err := os.ReadFile(dir + "official-site.zip")
	if err != nil {
		t.Fatal(err)
	}
	info, err := m.Inspect("theme", "", themeBytes)
	if err != nil || info.Block != "" || len(info.Slots) == 0 || len(m.Overview().Packages) != 0 {
		t.Fatalf("theme inspection: %+v %v", info, err)
	}
	if _, err = ReadArchive(bytes.NewReader(themeBytes), "wrong"); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted changed upload")
	}
	b, err := m.install(s, f)
	if err != nil {
		t.Fatal(err)
	}
	m.live.Store(s)
	data, err := os.ReadFile(dir + "notice.zip")
	if err != nil {
		t.Fatal(err)
	}
	p, err := inspectPlugin(data)
	if err != nil {
		t.Fatal(err)
	}
	var store pluginStore
	if err = store.install(b, p); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(store)
	if err != nil {
		t.Fatal(err)
	}
	row := themecatalog.Plugins{Theme: b.ID, Data: string(raw)}
	if err = db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Delete(&row)
		db.Delete(&themecatalog.Entity{}, 1)
		db.Where("revision >= ?", 0).Delete(&themecatalog.Release{})
		db.Where("digest = ?", b.Digest).Delete(&themecatalog.Profile{})
	})
	if err = m.cachePlugin(p, data); err != nil {
		t.Fatal(err)
	}
	if a := m.about(b.Digest); a == nil || a.Invalid || a.Cover == "" || a.Slots["sidebar"].Mobile == "" || a.Slots["sidebar"].Desktop == "" {
		t.Fatalf("theme about: %+v", a)
	}
	if a := m.about(p.Digest); a == nil || a.Invalid || a.Author == "" || a.Links["source"] == "" {
		t.Fatalf("plugin about: %+v", a)
	}
	if duplicate, err := m.Inspect("plugin", b.Digest, data); err != nil || duplicate.Block != "pkgInstalled" {
		t.Fatalf("plugin inspection: %+v %v", duplicate, err)
	}
	gen := uint64(0)
	edit := PluginEdit{Generation: &gen, Digest: b.Digest, Plugin: p.Digest, Enabled: true, SlotValues: Values{"compact": true}, Values: Values{"message": "hello"}}
	if duplicate, err := m.commitPlugin(t.Context(), 0, edit, p, data, nil); err != nil || duplicate.Generation != 0 || len(duplicate.Packages) != 1 {
		t.Fatalf("duplicate installation: %+v %v", duplicate, err)
	}
	saved, err := m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Generation != 1 || !saved.Config.Bindings[p.Digest].Enabled {
		t.Fatal("wrong write response")
	}
	if _, err = m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil, nil); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatal("stale edit")
	}
	if err = m.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	view, err := m.Plugins(edit)
	if err != nil || view.Generation != 1 || !view.Config.Bindings[p.Digest].Enabled || m.Overview().Revision != 0 {
		t.Fatalf("reload: %+v %v", view, err)
	}
	other := Manager{dir: t.TempDir()}
	if _, err = f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = other.install(&snapshot{}, f); err != nil {
		t.Fatal(err)
	}
	if err = other.cachePlugin(p, data[:len(data)-1]); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted corrupted archive")
	}
	if err = other.cachePlugin(p, data); err != nil {
		t.Fatal(err)
	}
	syncPeer := func() {
		t.Helper()
		if err := other.reload(t.Context()); err != nil || other.Overview().Fallback || other.Status().SettingsHash != m.Overview().SettingsHash {
			t.Fatalf("sync: %+v %v", other.Status(), err)
		}
	}
	syncPeer()
	if _, err := other.Check(1, "activate", b.Digest, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, asset := range append([]string{p.Entry}, p.Styles...) {
		resp := httptest.NewRecorder()
		other.ServeHTTP(resp, httptest.NewRequest("GET", "/site-assets/"+p.Digest+"/"+asset, nil))
		if resp.Code != 200 || resp.Body.Len() == 0 {
			t.Fatalf("not staged: %s", asset)
		}
	}
	change := func(action, digest string) {
		t.Helper()
		if err := m.commit(t.Context(), 0, m.Overview().Generation, action, digest, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := other.Check(other.Overview().Generation, "activate", Builtin, nil, nil); !errors.Is(err, themecatalog.ErrConflict) {
			t.Fatalf("stale peer preview: %v", err)
		}
		unready := func(uint64, string, bool, []string) bool { return false }
		if err := other.commit(t.Context(), 0, other.Overview().Generation, "activate", b.Digest, nil, nil, unready); !errors.Is(err, themecatalog.ErrConflict) {
			t.Fatalf("stale peer commit: %v", err)
		}
		syncPeer()
	}
	calls := 0
	block := func(g uint64, digest string, profiles bool, required []string) bool {
		calls++
		if g != 1 || digest != b.Digest || !profiles || len(required) != 1 || required[0] != p.Digest {
			t.Fatalf("unexpected activation requirements: %d %s %v %v", g, digest, profiles, required)
		}
		return false
	}
	check, err := m.Check(m.Overview().Generation, "activate", b.Digest, nil, block)
	if err != nil || !check.Pending || !strings.Contains(string(check.After.Slots), "hello") || m.Current() != nil || m.Status().Revision != 0 {
		t.Fatalf("activation preview: %+v %v", check, err)
	}
	if err := m.commit(t.Context(), 0, 1, "activate", b.Digest, nil, nil, block); !errors.Is(err, ErrPluginPending) {
		t.Fatalf("expected pending peer, got %v", err)
	}
	if row, err := themecatalog.Read(); err != nil || row.Generation != 1 || m.Current() != nil || calls != 2 {
		t.Fatalf("blocked release changed state: generation=%d calls=%d err=%v", row.Generation, calls, err)
	}
	change("activate", b.Digest)
	bad := edit
	current := m.Overview().Generation
	bad.Generation, bad.Plugin = &current, strings.Repeat("f", 64)
	if _, err = m.commitPlugin(t.Context(), 0, bad, Plugin{}, nil, block); !errors.Is(err, ErrInvalid) || calls != 2 {
		t.Fatalf("unknown plugin masked by peer state: %v", err)
	}
	first := string(other.Current().PublishedSlots)
	if !strings.Contains(first, "hello") || !strings.Contains(first, p.Digest) || !strings.Contains(first, "notice.css") {
		t.Fatal(first)
	}
	update := func(enabled bool, message string) {
		t.Helper()
		gen = m.Overview().Generation
		edit.Enabled = enabled
		edit.Values["message"] = message
		ready := func(_ uint64, _ string, _ bool, required []string) bool {
			return len(required) == 0 && !enabled || enabled && len(required) == 1 && required[0] == p.Digest
		}
		if _, err = m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil, ready); err != nil {
			t.Fatal(err)
		}
		syncPeer()
	}
	update(true, "second")
	if other.Status().Revision != 2 || !strings.Contains(string(other.Current().PublishedSlots), "second") {
		t.Fatal("edit missing")
	}
	catalog := m.Overview()
	if _, err = m.Check(catalog.Generation, "rollback", b.Digest, nil, nil); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatal("missing rollback revision")
	}
	check, err = m.Check(catalog.Generation, "rollback", b.Digest, catalog.PreviousRevision, nil)
	if err != nil || string(check.After.Slots) != first || string(m.Current().PublishedSlots) != string(check.Before.Slots) || m.Status().Revision != 2 {
		t.Fatalf("rollback preview: %+v %v", check, err)
	}
	change("rollback", b.Digest)
	restored, err := other.Plugins(edit)
	if err != nil || string(other.Current().PublishedSlots) != first || restored.Config.Bindings[p.Digest].Values["message"] != "hello" {
		t.Fatal("rollback lost plugin state")
	}
	update(false, "hello")
	update(false, "draft")
	if other.Status().Revision != 4 || len(other.Current().PublishedSlots) != 0 {
		t.Fatal("disabled change went live")
	}
	catalog = m.Overview()
	check, err = m.Check(catalog.Generation, "rollback", b.Digest, catalog.PreviousRevision, func(_ uint64, _ string, _ bool, required []string) bool {
		return len(required) == 0
	})
	if err != nil || !check.Pending || string(check.After.Slots) != first {
		t.Fatalf("rollback ignored archived plugin requirements: %+v %v", check, err)
	}
	change("rollback", b.Digest)
	change("activate", Builtin)
	if other.Current() != nil {
		t.Fatal("plugin leaked to builtin")
	}
	change("activate", b.Digest)
	if string(other.Current().PublishedSlots) != first {
		t.Fatal("switch lost plugin")
	}
	// Simulate a cold node with a valid release but no local plugin cache.
	failed := *m.live.Load()
	failed.Fallback = true
	failed.current = nil
	failed.status.Error = "activePlugin"
	failed.status.PluginAssets = nil
	failed.status.Missing = []string{p.Digest}
	m.live.Store(&failed)
	gen = failed.Generation
	edit.Enabled = true
	if _, err = m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil, nil); !errors.Is(err, ErrPluginPending) {
		t.Fatalf("allowed unavailable asset: %v", err)
	}
	update(false, "hello")
	if m.Overview().Fallback || m.Current() == nil || len(m.Current().PublishedSlots) != 0 {
		t.Fatal("cannot recover by disabling missing plugin")
	}
}
