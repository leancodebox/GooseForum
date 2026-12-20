package sitebundle

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

// Reserved keys cannot collide with a theme ID or a theme-defined slot.
const sitePlugins = "@site"
const globalSlot = "@global"

func builtinHost() *Bundle {
	return &Bundle{Manifest: Manifest{ID: Builtin, UseSiteColors: true}, Digest: Builtin, Slots: []Slot{{ID: "sidebar", Name: "Sidebar", Contract: 1, Standard: true}}}
}

func (m *Manager) pluginHost(c Catalog, digest string) (*Bundle, error) {
	if digest == Builtin {
		return builtinHost(), nil
	}
	return m.open(c, digest)
}

type directory map[string]*pluginStore

func loadDirectory(generation uint64) (directory, error) {
	rows, err := themecatalog.PluginDirectories()
	if err != nil {
		return nil, err
	}
	d := directory{}
	for _, row := range rows {
		var store pluginStore
		if err := json.Unmarshal([]byte(row.Data), &store); err != nil {
			return nil, err
		}
		d[row.Theme] = &store
	}
	return d, checkGeneration(generation)
}

func (d directory) store(key string) *pluginStore {
	if d[key] == nil {
		d[key] = &pluginStore{}
	}
	return d[key]
}

func (s *pluginStore) config(key string) PluginConfig {
	if s.Configs == nil {
		s.Configs = map[string]PluginConfig{}
	}
	c := s.Configs[key]
	if c.Bindings == nil {
		c.Bindings = map[string]Binding{}
	}
	if c.Slots == nil {
		c.Slots = map[string]Values{}
	}
	s.Configs[key] = c
	return c
}

func (d directory) view(b *Bundle, gen uint64) PluginView {
	v := PluginView{Generation: gen, Slots: b.Slots, Config: PluginConfig{Slots: map[string]Values{}, Bindings: map[string]Binding{}}, References: map[string][]string{}}
	for key, store := range d {
		v.Packages = append(v.Packages, store.Packages...)
		for digest, c := range store.Configs {
			for plugin, binding := range c.Bindings {
				if binding.Enabled {
					v.References[plugin] = append(v.References[plugin], digest)
				}
				if key == sitePlugins && digest == sitePlugins || key == b.ID && digest == b.Digest {
					v.Config.Bindings[plugin] = binding
				}
			}
			if key == b.ID && digest == b.Digest {
				v.Config.Slots = c.Slots
			}
		}
	}
	slices.SortFunc(v.Packages, func(a, b Plugin) int {
		return strings.Compare(a.ID+"@"+a.Version+a.Digest, b.ID+"@"+b.Version+b.Digest)
	})
	for _, refs := range v.References {
		slices.Sort(refs)
	}
	return v
}

func (m *Manager) Plugins(e PluginEdit) (PluginView, error) {
	s := m.live.Load()
	if e.Digest == "" {
		e.Digest = s.Active
	}
	b, err := m.pluginHost(s.Catalog, e.Digest)
	if err != nil {
		return PluginView{}, err
	}
	d, err := loadDirectory(s.Generation)
	if err != nil {
		return PluginView{}, err
	}
	return d.view(b, s.Generation), nil
}

func (p Plugin) directory() string {
	if p.Format == 2 {
		return sitePlugins
	}
	return p.Theme
}

func (p Plugin) compatible(b *Bundle) bool {
	if p.Target == "global" {
		return true
	}
	return slices.ContainsFunc(b.Slots, func(slot Slot) bool {
		return p.Slot == slot.ID && p.Contract == slot.Contract && (p.Target == "slot" && slot.Standard || p.Format == 1 && p.Theme == b.ID)
	})
}

func (s *pluginStore) editSite(p Plugin, e PluginEdit) error {
	c := s.config(sitePlugins)
	if e.Values == nil {
		return ErrInvalid
	}
	if _, err := settings(p.Fields, e.Values); err != nil {
		return err
	}
	for _, other := range s.Packages {
		if e.Enabled && other.Digest != p.Digest && c.Bindings[other.Digest].Enabled && (p.ID == other.ID || p.Slot != "" && p.Slot == other.Slot) {
			return &FieldError{"slot", "pluginBusy"}
		}
	}
	c.Bindings[p.Digest] = Binding{Enabled: e.Enabled, Values: e.Values}
	return nil
}

func (s *pluginStore) remove(p Plugin) error {
	for _, c := range s.Configs {
		if c.Bindings[p.Digest].Enabled {
			return &FieldError{"plugin", "pluginInUse"}
		}
	}
	for _, c := range s.Configs {
		delete(c.Bindings, p.Digest)
	}
	s.Packages = slices.DeleteFunc(s.Packages, func(item Plugin) bool { return item.Digest == p.Digest })
	return nil
}
