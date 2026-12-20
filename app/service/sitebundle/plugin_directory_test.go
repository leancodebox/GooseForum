package sitebundle

import (
	"encoding/json"
	"errors"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortablePluginRelease(t *testing.T) {
	global := Plugin{PluginManifest: PluginManifest{Format: 2, Target: "global", ID: "analytics", Entry: "assets/main.js"}, Digest: hash("global")}
	sidebar := Plugin{PluginManifest: PluginManifest{Format: 2, Target: "slot", ID: "notice", Slot: "sidebar", Contract: 1, Entry: "assets/main.js"}, Digest: hash("notice")}
	store := pluginStore{Packages: []Plugin{global, sidebar}}
	for _, p := range store.Packages {
		if !p.validTarget() {
			t.Fatal("invalid target", p)
		}
		if err := store.editSite(p, PluginEdit{Values: Values{}, Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	for _, b := range []*Bundle{builtinHost(), {Slots: []Slot{{ID: "sidebar", Contract: 1}}}, {}, builtinHost()} {
		var r runtimeConfig
		if err := (&pluginStore{}).freeze(b, &store, &r); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.SlotsJSON, global.Digest) || strings.Contains(r.SlotsJSON, sidebar.Digest) != (b.ID == Builtin) {
			t.Fatal(r.SlotsJSON)
		}
	}
	if (PluginManifest{Format: 2, Target: "global", Theme: "demo"}).validTarget() {
		t.Fatal("accepted mixed scope")
	}
}

func TestGlobalPluginOnBuiltinTheme(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}, &themecatalog.Plugins{}); err != nil {
		t.Fatal(err)
	}
	m := Manager{dir: t.TempDir()}
	p := Plugin{PluginManifest: PluginManifest{Format: 2, Target: "global", ID: "metrics", Version: "1.0.0", Entry: "assets/metrics.js"}, Digest: hash("metrics")}
	dir := filepath.Join(m.dir, p.Digest, "assets")
	if err := os.MkdirAll(dir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metrics.js"), []byte("export function mount(){}"), 0600); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(pluginStore{Packages: []Plugin{p}})
	row := themecatalog.Plugins{Theme: sitePlugins, Data: string(data)}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&row)
	defer db.Delete(&themecatalog.Entity{}, 1)
	m.live.Store(&snapshot{Catalog: Catalog{Active: Builtin}, status: Status{PluginAssets: []string{p.Digest}}})
	gen := uint64(0)
	for _, enabled := range []bool{true, false} {
		e := PluginEdit{Plugin: p.Digest, Generation: &gen, Values: Values{}, Enabled: enabled}
		view, err := m.commitPlugin(t.Context(), 0, e, Plugin{}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		gen = view.Generation
		peer := Manager{dir: m.dir}
		if err := peer.reload(t.Context()); err != nil {
			t.Fatal(err)
		}
		for _, node := range []*Manager{&m, &peer} {
			if node.AdminPlugins(Builtin, view).Published[p.Digest] != enabled {
				t.Fatal("admin plugin status differs from the published release")
			}
			if node.Overview().Fallback || node.Overview().Active != Builtin {
				t.Fatal(node.Overview())
			}
			current := node.Current()
			if enabled && (current == nil || !strings.Contains(string(current.PublishedSlots), p.Digest)) || !enabled && current != nil {
				t.Fatalf("enabled=%v bundle=%+v", enabled, current)
			}
		}
	}
}

func TestPluginRemovalAfterThemeDeletion(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}, &themecatalog.Plugins{}); err != nil {
		t.Fatal(err)
	}
	p := Plugin{PluginManifest: PluginManifest{Format: 1, ID: "test", Theme: "gone", Slot: "sidebar"}, Digest: hash("v1")}
	other := p
	other.Digest = hash("v2")
	store := pluginStore{Packages: []Plugin{p, other}}
	for _, digest := range []string{"a", "b"} {
		c := store.config(digest)
		c.Bindings[p.Digest] = Binding{Enabled: true, Values: Values{}}
		c.Bindings[other.Digest] = Binding{Values: Values{}}
		c.Slots["sidebar"] = Values{"compact": true}
	}
	data, _ := json.Marshal(store)
	row := themecatalog.Plugins{Theme: p.Theme, Data: string(data)}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&row)
	defer db.Delete(&themecatalog.Entity{}, 1)
	m := Manager{dir: t.TempDir()}
	m.live.Store(&snapshot{Catalog: Catalog{Active: Builtin}})
	gen := uint64(0)
	edit := PluginEdit{Plugin: p.Digest, Generation: &gen, Action: "remove"}
	change := func() (PluginView, error) { return m.commitPlugin(t.Context(), 0, edit, Plugin{}, nil, nil) }
	if _, err := change(); err == nil {
		t.Fatal("removed enabled plugin")
	}
	edit.Action = "disableAll"
	v, err := change()
	if err != nil || len(v.References[p.Digest]) != 0 {
		t.Fatal(v, err)
	}
	edit.Action = "remove"
	if _, err = change(); !errors.Is(err, themecatalog.ErrConflict) {
		t.Fatal("stale request", err)
	}
	gen = v.Generation
	v, err = change()
	if err != nil || len(v.Packages) != 1 || v.Packages[0].Digest != other.Digest {
		t.Fatal(v, err)
	}
	d, err := loadDirectory(v.Generation)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range d[p.Theme].Configs {
		if _, ok := c.Bindings[p.Digest]; ok || len(c.Bindings) != 1 || c.Slots["sidebar"]["compact"] != true {
			t.Fatal(c)
		}
	}
}
