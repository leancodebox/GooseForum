package sitebundle

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

type Slot struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Contract int     `json:"contract"`
	Multiple bool    `json:"multiple,omitempty"`
	Fields   []Field `json:"fields,omitempty"`
}

func parseSlots(data []byte) ([]Slot, bool) {
	var manifest struct {
		Slots []Slot `json:"slots"`
	}
	if jsonv2.Unmarshal(data, &manifest) != nil || len(manifest.Slots) > 64 {
		return nil, true
	}
	seen := map[string]bool{}
	budget := 64
	for _, s := range manifest.Slots {
		if seen[s.ID] || !idPattern.MatchString(s.ID) || strings.TrimSpace(s.Name) == "" || s.Contract < 1 || !validFields(s.Fields, &budget, false) {
			return nil, true
		}
		seen[s.ID] = true
	}
	return manifest.Slots, false
}

type PluginManifest struct {
	Format   int      `json:"format"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Theme    string   `json:"theme"`
	Slot     string   `json:"slot"`
	Contract int      `json:"contract"`
	Entry    string   `json:"entry"`
	Styles   []string `json:"styles,omitempty"`
	Fields   []Field  `json:"fields,omitempty"`
}
type Plugin struct {
	PluginManifest
	Digest string `json:"digest"`
}

func inspectPlugin(data []byte) (Plugin, error) {
	dir, err := os.MkdirTemp("", "goose-plugin-")
	if err != nil {
		return Plugin{}, err
	}
	defer os.RemoveAll(dir)
	if len(data) > MaxSize || extract(data, dir, "plugin.json") != nil {
		return Plugin{}, ErrInvalid
	}
	return readPlugin(dir, hash(string(data)))
}
func readPlugin(dir, digest string) (Plugin, error) {
	raw, err := os.ReadFile(dir + "/plugin.json")
	var p Plugin
	budget := 64
	if err != nil || jsonv2.Unmarshal(raw, &p.PluginManifest, jsonv2.RejectUnknownMembers(true)) != nil ||
		p.Format != 1 || !idPattern.MatchString(p.ID) || !versionPattern.MatchString(p.Version) || strings.TrimSpace(p.Name) == "" ||
		!idPattern.MatchString(p.Theme) || !idPattern.MatchString(p.Slot) || p.Contract < 1 || !validFields(p.Fields, &budget, false) {
		return Plugin{}, ErrInvalid
	}
	valid := func(name string) bool {
		if !validAsset(name) {
			return false
		}
		info, err := os.Stat(dir + "/" + name)
		return err == nil && info.Mode().IsRegular() && info.Size() > 0
	}
	if !valid(p.Entry) || path.Ext(p.Entry) != ".js" && path.Ext(p.Entry) != ".mjs" {
		return Plugin{}, ErrInvalid
	}
	for _, style := range p.Styles {
		if !valid(style) || path.Ext(style) != ".css" {
			return Plugin{}, ErrInvalid
		}
	}
	p.Digest = digest
	return p, nil
}

type Binding struct {
	Enabled bool   `json:"enabled"`
	Values  Values `json:"values"`
}
type PluginConfig struct {
	Slots    map[string]Values  `json:"slots"`
	Bindings map[string]Binding `json:"bindings"`
}
type pluginStore struct {
	Packages []Plugin                `json:"packages"`
	Configs  map[string]PluginConfig `json:"configs"`
}
type PluginView struct {
	Generation uint64       `json:"generation"`
	Slots      []Slot       `json:"slots"`
	Packages   []Plugin     `json:"packages"`
	Config     PluginConfig `json:"config"`
}
type PluginEdit struct {
	Generation *uint64 `json:"generation"`
	Digest     string  `json:"digest"`
	Plugin     string  `json:"plugin"`
	Enabled    bool    `json:"enabled"`
	Values     Values  `json:"values"`
	SlotValues Values  `json:"slotValues"`
}

func (s *pluginStore) load(b *Bundle, generation uint64) (PluginView, error) {
	data, err := themecatalog.PluginData(b.ID)
	if err != nil {
		return PluginView{}, err
	}
	if err = json.Unmarshal([]byte(data), s); err != nil {
		return PluginView{}, err
	}
	if s.Configs == nil {
		s.Configs = map[string]PluginConfig{}
	}
	if _, ok := s.Configs[b.Digest]; !ok {
		s.Configs[b.Digest] = PluginConfig{map[string]Values{}, map[string]Binding{}}
	}
	row, err := themecatalog.Read()
	if err != nil {
		return PluginView{}, err
	}
	if row.Generation != generation {
		return PluginView{}, themecatalog.ErrConflict
	}
	return PluginView{generation, b.Slots, s.Packages, s.Configs[b.Digest]}, nil
}

func (s *pluginStore) install(b *Bundle, p Plugin) error {
	if p.Theme != b.ID {
		return &FieldError{"theme", "pluginTheme"}
	}
	for _, old := range s.Packages {
		if old.Digest == p.Digest {
			return nil
		}
		if old.ID == p.ID && old.Version == p.Version {
			return themecatalog.ErrConflict
		}
	}
	if len(s.Packages) >= 64 {
		return ErrInvalid
	}
	s.Packages = append(s.Packages, p)
	return nil
}

func (s *pluginStore) edit(b *Bundle, e PluginEdit) error {
	config := s.Configs[b.Digest]
	idx := slices.IndexFunc(s.Packages, func(p Plugin) bool { return p.Digest == e.Plugin })
	if idx < 0 {
		return ErrInvalid
	}
	p := s.Packages[idx]
	i := slices.IndexFunc(b.Slots, func(slot Slot) bool { return slot.ID == p.Slot })
	if i < 0 {
		return &FieldError{"slot", "pluginSlot"}
	}
	slot := b.Slots[i]
	if slot.Contract != p.Contract {
		return &FieldError{"contract", "pluginContract"}
	}
	if e.Enabled {
		for _, other := range s.Packages {
			if other.Digest != p.Digest && config.Bindings[other.Digest].Enabled && (other.ID == p.ID || other.Slot == p.Slot) {
				return &FieldError{"slot", "pluginBusy"}
			}
		}
	}
	if e.Values == nil || e.SlotValues == nil {
		return ErrInvalid
	}
	if _, err := settings(slot.Fields, e.SlotValues); err != nil {
		if field, ok := err.(*FieldError); ok {
			field.Path = "slot." + field.Path
		}
		return err
	}
	if _, err := settings(p.Fields, e.Values); err != nil {
		return err
	}
	config.Slots[p.Slot] = e.SlotValues
	config.Bindings[p.Digest] = Binding{e.Enabled, e.Values}
	return nil
}

func (m *Manager) Plugins(e PluginEdit) (PluginView, error) {
	s := m.live.Load()
	if e.Digest == Builtin {
		return PluginView{Generation: s.Generation}, nil
	}
	b, err := m.open(s.Catalog, e.Digest)
	if err != nil || b.InvalidSlots {
		return PluginView{}, ErrInvalid
	}
	var store pluginStore
	return store.load(b, s.Generation)
}

func ChangePlugin(ctx context.Context, user uint64, e PluginEdit, archive []byte) (PluginView, error) {
	var p Plugin
	if archive != nil {
		var err error
		p, err = inspectPlugin(archive)
		if err != nil {
			return PluginView{}, err
		}
	}
	view, err := Site.commitPlugin(ctx, user, e, p, archive)
	if err == nil && view.Generation != *e.Generation {
		_ = changes.Changed(ctx)
	}
	return view, err
}

func (m *Manager) commitPlugin(ctx context.Context, user uint64, e PluginEdit, p Plugin, archive []byte) (PluginView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := *m.live.Load()
	if e.Generation == nil || *e.Generation != next.Generation {
		return PluginView{}, themecatalog.ErrConflict
	}
	b, err := m.open(next.Catalog, e.Digest)
	if err != nil || b == nil || b.InvalidSlots {
		return PluginView{}, ErrInvalid
	}
	var store pluginStore
	view, err := store.load(b, next.Generation)
	if err != nil {
		return PluginView{}, err
	}
	if archive != nil {
		if err = store.install(b, p); err != nil {
			return PluginView{}, err
		}
		if len(view.Packages) == len(store.Packages) {
			return view, nil
		}
		view.Packages = store.Packages
	} else if err = store.edit(b, e); err != nil {
		return PluginView{}, err
	}
	data, err := json.Marshal(store)
	if err != nil || len(data) > 4<<20 {
		return PluginView{}, ErrInvalid
	}
	if archive != nil {
		if err = m.cachePlugin(p, archive); err != nil {
			return PluginView{}, err
		}
		if err = storeArchive(ctx, user, p.Digest, archive); err != nil {
			return PluginView{}, err
		}
	}
	u := themecatalog.Update{Plugins: &themecatalog.Plugins{Theme: b.ID, Data: string(data)}}
	if archive == nil && next.Active == e.Digest {
		if next.Fallback {
			// The published snapshot is intact. Allow disabling the missing asset;
			// publish still checks every plugin left in the candidate release.
			if next.status.Error != "activePlugin" || e.Enabled || !slices.Contains(next.status.Missing, e.Plugin) {
				return PluginView{}, ErrPluginPending
			}
			next.Fallback = false
			next.status.Error = "plugins"
		}
		if err = next.publish(m, "plugins", e.Digest, nil, &u); err != nil {
			return PluginView{}, err
		}
	}
	if next.Generation == 0 && next.SettingsHash != "" && len(u.Releases) == 0 {
		initial, err := next.release()
		if err != nil {
			return PluginView{}, err
		}
		u.Releases = []themecatalog.Release{initial}
	}
	next.Generation++
	if err = m.persist(&next, *e.Generation, u); err != nil {
		return PluginView{}, err
	}
	view.Generation = next.Generation
	return view, nil
}
