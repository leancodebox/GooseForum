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

func releaseHash(r themecatalog.Release) string {
	if r.SlotsJSON == "" {
		return hash(r.SettingsJSON)
	}
	return hash(r.SettingsJSON + "\n" + r.SlotsJSON)
}

// ReleaseReady checks a pre-sampled node report without I/O under the publication lock.
type ReleaseReady func(generation uint64, digest string, profiles bool, plugins []string) bool

func (s *snapshot) checkAssets(r themecatalog.Release) ([]string, error) {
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

func (store *pluginStore) freeze(b *Bundle, r *themecatalog.Release) error {
	config := store.Configs[b.Digest]
	bindings, err := json.Marshal(config)
	if err != nil {
		return err
	}
	r.BindingsJSON = string(bindings)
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
		data, err := settings(p.Fields, binding.Values)
		if err != nil {
			return err
		}
		prefix := "/site-assets/" + p.Digest + "/"
		styles := make([]string, len(p.Styles))
		for i, file := range p.Styles {
			styles[i] = prefix + file
		}
		plugin := publishedPlugin{p.ID, p.Version, p.Digest, prefix + p.Entry, styles, json.RawMessage(data)}
		slots[p.Slot] = publishedSlot{p.Contract, json.RawMessage(slotData), []publishedPlugin{plugin}}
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

func (s *snapshot) prepareSlots(b *Bundle, r *themecatalog.Release, u *themecatalog.Update, rollback bool) error {
	if b == nil || len(b.Slots) == 0 {
		return nil
	}
	var store pluginStore
	if u.Plugins != nil {
		if err := json.Unmarshal([]byte(u.Plugins.Data), &store); err != nil {
			return err
		}
	} else if _, err := store.load(b, s.Generation); err != nil {
		return err
	}
	if rollback {
		cfg := PluginConfig{Slots: map[string]Values{}, Bindings: map[string]Binding{}}
		if r.BindingsJSON != "" {
			if err := json.Unmarshal([]byte(r.BindingsJSON), &cfg); err != nil {
				return err
			}
		}
		store.Configs[b.Digest] = cfg
		data, err := json.Marshal(store)
		if err != nil || len(data) > 4<<20 {
			return ErrInvalid
		}
		u.Plugins = &themecatalog.Plugins{Theme: b.ID, Data: string(data)}
	} else if err := store.freeze(b, r); err != nil {
		return err
	}
	return nil
}
