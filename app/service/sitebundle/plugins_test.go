package sitebundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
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

func TestExamplePlugin(t *testing.T) {
	dir := "../../../resource/dist/"
	if os.Getenv("TEST_THEME_ZIPS") == "" {
		t.Skip("run pnpm build:theme and set TEST_THEME_ZIPS=1")
	}
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}, &themecatalog.Plugins{}); err != nil {
		t.Fatal(err)
	}
	m := Manager{dir: t.TempDir()}
	s := &snapshot{Catalog: Catalog{Active: Builtin}}
	f, err := os.Open(dir + "official-site.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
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
	t.Cleanup(func() { db.Delete(&row); db.Delete(&themecatalog.Entity{}, 1) })
	gen := uint64(0)
	edit := PluginEdit{Generation: &gen, Digest: b.Digest, Plugin: p.Digest, Enabled: true, SlotValues: Values{"compact": true}, Values: Values{"message": "hello"}}
	if duplicate, err := m.commitPlugin(t.Context(), 0, edit, p, data); err != nil || duplicate.Generation != 0 || len(duplicate.Packages) != 1 {
		t.Fatalf("duplicate installation: %+v %v", duplicate, err)
	}
	saved, err := m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Generation != 1 || !saved.Config.Bindings[p.Digest].Enabled {
		t.Fatal("wrong write response")
	}
	if _, err = m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatal("stale edit")
	}
	if err = m.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	view, err := m.Plugins(edit)
	if err != nil || view.Generation != 1 || !view.Config.Bindings[p.Digest].Enabled || m.Overview().Revision != 0 {
		t.Fatalf("reload: %+v %v", view, err)
	}
}
