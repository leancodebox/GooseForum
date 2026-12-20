package sitebundle

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

var ErrPluginPending = errors.New("plugin assets not ready")

type publishedPlugin struct {
	ID       string          `json:"id"`
	Version  string          `json:"version"`
	Digest   string          `json:"digest"`
	Entry    string          `json:"entry"`
	Styles   []string        `json:"styles"`
	Settings json.RawMessage `json:"settings"`
}
type publishedSlot struct {
	Contract int               `json:"contract"`
	Settings json.RawMessage   `json:"settings"`
	Plugins  []publishedPlugin `json:"plugins"`
}

func releaseHash(r runtimeConfig) string {
	if r.SlotsJSON == "" {
		return hash(r.SettingsJSON)
	}
	return hash(r.SettingsJSON + "\n" + r.SlotsJSON)
}

// ReleaseReady checks a pre-sampled node report without I/O under the publication lock.
type ReleaseReady func(generation uint64, digest string, profiles bool, plugins []string) bool

func (s *snapshot) checkAssets(r runtimeConfig) ([]string, error) {
	var required []string
	if r.SlotsJSON == "" {
		return nil, nil
	}
	var slots map[string]publishedSlot
	if json.Unmarshal([]byte(r.SlotsJSON), &slots) != nil {
		return nil, ErrInvalid
	}
	for _, slot := range slots {
		for _, plugin := range slot.Plugins {
			if !slices.Contains(s.status.PluginAssets, plugin.Digest) {
				return nil, ErrPluginPending
			}
			required = append(required, plugin.Digest)
		}
	}
	return required, nil
}

func (p Plugin) published(values Values) (publishedPlugin, error) {
	data, err := settings(p.Fields, values)
	if err != nil {
		return publishedPlugin{}, err
	}
	prefix := "/site-assets/" + p.Digest + "/"
	styles := make([]string, len(p.Styles))
	for i, file := range p.Styles {
		styles[i] = prefix + file
	}
	return publishedPlugin{p.ID, p.Version, p.Digest, prefix + p.Entry, styles, json.RawMessage(data)}, nil
}

func (store *pluginStore) freeze(b *Bundle, site *pluginStore, r *runtimeConfig) error {
	config := store.Configs[b.Digest]
	slots := map[string]publishedSlot{}
	for _, p := range store.Packages {
		binding := config.Bindings[p.Digest]
		if !binding.Enabled {
			continue
		}
		if err := store.edit(b, PluginEdit{Plugin: p.Digest, Enabled: true, Values: binding.Values, SlotValues: config.Slots[p.Slot]}); err != nil {
			return err
		}
		idx := slices.IndexFunc(b.Slots, func(slot Slot) bool { return slot.ID == p.Slot })
		slotData, err := settings(b.Slots[idx].Fields, config.Slots[p.Slot])
		if err != nil {
			return err
		}
		plugin, err := p.published(binding.Values)
		if err != nil {
			return err
		}
		slots[p.Slot] = publishedSlot{p.Contract, json.RawMessage(slotData), []publishedPlugin{plugin}}
	}
	// An explicitly bound theme plugin takes precedence over a portable slot.
	for _, p := range site.Packages {
		binding := site.Configs[sitePlugins].Bindings[p.Digest]
		if !binding.Enabled || !p.compatible(b) {
			continue
		}
		name := globalSlot
		if p.Target == "slot" {
			name = p.Slot
			if _, used := slots[name]; used {
				continue
			}
		}
		plugin, err := p.published(binding.Values)
		if err != nil {
			return err
		}
		slot := slots[name]
		slot.Contract = 1
		slot.Settings = json.RawMessage("{}")
		slot.Plugins = append(slot.Plugins, plugin)
		slots[name] = slot
	}
	if len(slots) > 0 {
		raw, err := json.Marshal(slots)
		if err != nil || len(raw) > 4<<20 {
			return ErrInvalid
		}
		r.SlotsJSON = string(raw)
	}
	// Keep the release addressable when the last plugin on a fieldless theme is disabled.
	if len(slots) > 0 || r.SettingsHash != "" || len(config.Bindings) > 0 {
		r.SettingsHash = releaseHash(*r)
	}
	return nil
}

func (s *snapshot) prepareSlots(b *Bundle, r *runtimeConfig, u *themecatalog.Update) error {
	read := func(key string, store *pluginStore) error {
		if u.Plugins != nil && u.Plugins.Theme == key {
			return json.Unmarshal([]byte(u.Plugins.Data), store)
		}
		data, err := themecatalog.PluginData(key)
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(data), store)
	}
	var local, site pluginStore
	if len(b.Slots) > 0 {
		if err := read(b.ID, &local); err != nil {
			return err
		}
	}
	if err := read(sitePlugins, &site); err != nil {
		return err
	}
	if err := checkGeneration(s.Generation); err != nil {
		return err
	}
	return local.freeze(b, &site, r)
}
