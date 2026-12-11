package sitebundle

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
)

func (m *Manager) syncPlugins(ctx context.Context, s *snapshot) {
	seen := map[string]bool{}
	for _, theme := range s.Packages {
		if !theme.HasSlots || seen[theme.ID] {
			continue
		}
		seen[theme.ID] = true
		data, err := themecatalog.PluginData(theme.ID)
		var index struct {
			Packages []Plugin `json:"packages"`
		}
		if err != nil || json.Unmarshal([]byte(data), &index) != nil {
			s.status.Error = "plugins"
			continue
		}
		for _, p := range index.Packages {
			if err = m.ensurePlugin(ctx, p); err != nil {
				slog.Warn("plugin cache sync failed", "plugin", p.ID, "err", err)
				s.status.Missing = append(s.status.Missing, p.Digest)
				s.status.Error = "plugins"
				continue
			}
			s.status.PluginAssets = append(s.status.PluginAssets, p.Digest)
		}
	}
}

func (m *Manager) ensurePlugin(ctx context.Context, p Plugin) error {
	if !validDigest(p.Digest) {
		return ErrInvalid
	}
	dir := filepath.Join(m.dir, p.Digest)
	complete := func() bool {
		for _, file := range append([]string{p.Entry}, p.Styles...) {
			if !validAsset(file) {
				return false
			}
			info, err := os.Stat(filepath.Join(dir, file))
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return false
			}
		}
		return true
	}
	if complete() {
		return nil
	}
	object, err := filestorage.Attachments().Open(ctx, archiveName(p.Digest))
	if err != nil {
		return err
	}
	defer object.Body.Close()
	data, err := io.ReadAll(io.LimitReader(object.Body, MaxSize+1))
	if err != nil {
		return err
	}
	return m.cachePlugin(p, data)
}

func (m *Manager) cachePlugin(p Plugin, data []byte) error {
	if len(data) > MaxSize || !validDigest(p.Digest) || hash(string(data)) != p.Digest {
		return ErrInvalid
	}
	if err := os.MkdirAll(m.dir, 0750); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(m.dir, ".plugin-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = extract(data, stage, "plugin.json"); err != nil {
		return err
	}
	dir := filepath.Join(m.dir, p.Digest)
	if err = os.Rename(stage, dir); err != nil {
		return replaceCache(stage, dir)
	}
	return nil
}

// RequiredPlugins computes the candidate, not the active set: disabling a broken plugin must remain possible.
func (m *Manager) RequiredPlugins(digest string, rollback bool, edit *PluginEdit) ([]string, error) {
	s := m.live.Load()
	if !slices.ContainsFunc(s.Packages, func(p Package) bool { return p.Digest == digest && p.HasSlots }) {
		return nil, nil
	}
	var cfg PluginConfig
	if rollback && s.PreviousRevision != nil {
		r, err := themecatalog.Published(*s.PreviousRevision)
		if err != nil {
			return nil, err
		}
		if r.BindingsJSON != "" {
			if err = json.Unmarshal([]byte(r.BindingsJSON), &cfg); err != nil {
				return nil, err
			}
		}
	} else {
		view, err := m.Plugins(PluginEdit{Digest: digest})
		if err != nil {
			return nil, err
		}
		cfg = view.Config
	}
	if edit != nil {
		cfg.Bindings[edit.Plugin] = Binding{Enabled: edit.Enabled}
	}
	var required []string
	for d, b := range cfg.Bindings {
		if b.Enabled {
			required = append(required, d)
		}
	}
	return required, nil
}
