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
	Standard bool    `json:"standard,omitempty"`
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
	Target   string   `json:"target,omitempty"`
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

func (p PluginManifest) validTarget() bool {
	switch p.Format {
	case 1:
		return p.Target == "" && idPattern.MatchString(p.Theme) && idPattern.MatchString(p.Slot) && p.Contract > 0
	case 2:
		if p.Theme != "" {
			return false
		}
		switch p.Target {
		case "global":
			return p.Slot == "" && p.Contract == 0
		case "slot":
			return p.Slot == "sidebar" && p.Contract == 1
		}
	}
	return false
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
		!p.validTarget() || !idPattern.MatchString(p.ID) || !versionPattern.MatchString(p.Version) || strings.TrimSpace(p.Name) == "" ||
		!validFields(p.Fields, &budget, false) {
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
	References map[string][]string `json:"references,omitempty"`
	Generation uint64              `json:"generation"`
	Slots      []Slot              `json:"slots"`
	Packages   []Plugin            `json:"packages"`
	Config     PluginConfig        `json:"config"`
}
type PluginEdit struct {
	Action     string  `json:"action,omitempty"`
	Generation *uint64 `json:"generation"`
	Digest     string  `json:"digest"`
	Plugin     string  `json:"plugin"`
	Enabled    bool    `json:"enabled"`
	Values     Values  `json:"values"`
	SlotValues Values  `json:"slotValues"`
}

func (s *pluginStore) install(owner string, p Plugin) error {
	if p.directory() != owner {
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

func ChangePlugin(ctx context.Context, user uint64, e PluginEdit, archive []byte, ready ReleaseReady) (PluginView, error) {
	var p Plugin
	if archive != nil {
		var err error
		p, err = inspectPlugin(archive)
		if err != nil {
			return PluginView{}, err
		}
	}
	view, err := Site.commitPlugin(ctx, user, e, p, archive, ready)
	if err == nil && view.Generation != *e.Generation {
		_ = changes.Changed(ctx)
	}
	return view, err
}

func (m *Manager) commitPlugin(ctx context.Context, user uint64, e PluginEdit, p Plugin, archive []byte, ready ReleaseReady) (PluginView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := *m.live.Load()
	if e.Generation == nil || *e.Generation != next.Generation {
		return PluginView{}, themecatalog.ErrConflict
	}
	if e.Digest == "" {
		e.Digest = next.Active
	}
	b, err := m.pluginHost(next.Catalog, e.Digest)
	if err != nil {
		return PluginView{}, err
	}
	d, err := loadDirectory(next.Generation)
	if err != nil {
		return PluginView{}, err
	}
	view := d.view(b, next.Generation)
	if archive == nil {
		i := slices.IndexFunc(view.Packages, func(item Plugin) bool { return item.Digest == e.Plugin })
		if i < 0 {
			return PluginView{}, ErrInvalid
		}
		p = view.Packages[i]
	}
	store := d.store(p.directory())
	publish := false
	switch {
	case archive != nil:
		n := len(store.Packages)
		if err = store.install(p.directory(), p); err != nil {
			return PluginView{}, err
		}
		if n == len(store.Packages) {
			return view, nil
		}
	case e.Action == "remove":
		if err = store.remove(p); err != nil {
			return PluginView{}, err
		}
		_, publish = store.Configs[next.Active]
	case e.Action == "disableAll":
		for digest, c := range store.Configs {
			binding := c.Bindings[p.Digest]
			if binding.Enabled {
				binding.Enabled = false
				c.Bindings[p.Digest] = binding
				publish = publish || digest == sitePlugins || digest == next.Active
			}
		}
	case e.Action != "":
		return PluginView{}, ErrInvalid
	case p.Format == 2:
		if err = store.editSite(p, e); err != nil {
			return PluginView{}, err
		}
		publish = true
	default:
		if b.ID != p.Theme || b.InvalidSlots {
			return PluginView{}, ErrInvalid
		}
		store.config(b.Digest)
		if err = store.edit(b, e); err != nil {
			return PluginView{}, err
		}
		publish = e.Digest == next.Active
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
	u := themecatalog.Update{Plugins: &themecatalog.Plugins{Theme: p.directory(), Data: string(data)}}
	if publish {
		if next.Fallback {
			if next.status.Error != "activePlugin" || e.Enabled || !slices.Contains(next.status.Missing, e.Plugin) {
				return PluginView{}, ErrPluginPending
			}
			next.Fallback = false
			next.status.Error = "plugins"
		}
		if err = next.publish(m, "plugins", next.Active, nil, &u, ready); err != nil {
			return PluginView{}, err
		}
	}
	next.Generation++
	if err = m.persist(&next, *e.Generation, u); err != nil {
		return PluginView{}, err
	}
	return d.view(b, next.Generation), nil
}
