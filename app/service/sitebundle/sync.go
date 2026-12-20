package sitebundle

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"gorm.io/gorm"
)

// Status is immutable after publication and can be read by the heartbeat without I/O.
type Status struct {
	PluginRuntime bool     `json:"pluginRuntime"`
	PluginAssets  []string `json:"pluginAssets,omitempty"`
	SettingsHash  string   `json:"settingsHash,omitempty"`
	Profiles      bool     `json:"profiles"`
	Generation    uint64   `json:"generation"`
	Target        uint64   `json:"target"`
	Revision      uint64   `json:"revision"`
	ID            string   `json:"id"`
	Version       string   `json:"version,omitempty"`
	Digest        string   `json:"digest"`
	Ready         int      `json:"ready"`
	Total         int      `json:"total"`
	Error         string   `json:"error,omitempty"`
	Missing       []string `json:"missing,omitempty"`
}

func (s *Status) observe(next *snapshot) {
	s.Profiles = true
	s.PluginRuntime = true
	if !next.Fallback {
		s.SettingsHash = next.SettingsHash
	}
	s.Generation = next.Generation
	s.Target = next.Revision
	s.Total = len(next.Packages)
	s.ID, s.Version, s.Digest = Builtin, "", Builtin
	if next.current != nil {
		s.ID, s.Version, s.Digest = next.current.ID, next.current.Version, next.current.Digest
		s.Revision = next.current.Revision
	} else if !next.Fallback {
		s.Revision = next.Revision
	}
}

func (m *Manager) Status() *Status {
	if s := m.live.Load(); s != nil {
		return &s.status
	}
	return nil
}

func Resync(ctx context.Context) error { return changes.Changed(ctx) }

// Reserve the private attachment namespace so public image routes never serve archives.
func archiveName(digest string) string { return "attachment-theme-" + digest }

func storeArchive(ctx context.Context, userID uint64, digest string, data []byte) error {
	files := filestorage.Attachments()
	name := archiveName(digest)
	if _, err := files.Stat(ctx, name); !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	_, err := files.Put(ctx, filestorage.PutRequest{Name: name, UserId: userID, ContentType: "application/zip", Size: int64(len(data)), Data: data})
	return err
}

func (m *Manager) ensure(ctx context.Context, c Catalog, p Package) (*Bundle, error) {
	b, err := m.open(c, p.Digest)
	if err == nil || !p.Shared || !validDigest(p.Digest) {
		return b, err
	}
	object, err := filestorage.Attachments().Open(ctx, archiveName(p.Digest))
	if err != nil {
		return nil, err
	}
	defer object.Body.Close()
	b, err = m.unpack(object.Body, c, p.Digest)
	if err != nil {
		return nil, err
	}
	b.Revision = c.Revision
	return b, nil
}

func (p *Package) describe(b *Bundle) {
	p.HasSlots = len(b.Slots) > 0
	p.HasFields = len(b.Fields) > 0
	p.InvalidFields = b.InvalidFields
	_, err := settings(b.Fields, nil)
	p.NeedsSetup = err != nil
}

func (m *Manager) syncPackages(ctx context.Context, s, old *snapshot) {
	// Prioritize the active theme when rebuilding an empty local cache.
	for _, active := range []bool{true, false} {
		for i, p := range s.Packages {
			if (p.Digest == s.Active) != active {
				continue
			}
			b, err := m.ensure(ctx, s.Catalog, p)
			if err != nil {
				slog.Warn("theme cache sync failed", "theme", p.ID, "digest", p.Digest, "err", err)
				s.status.Error = "assets"
				s.status.Missing = append(s.status.Missing, p.Digest)
				continue
			}
			s.status.Ready++
			s.Packages[i].HasSlots = len(b.Slots) > 0
			if !p.HasFields {
				s.Packages[i].describe(b)
			}
			if active {
				s.current = b
			}
		}
	}
	m.syncPlugins(ctx, s)
	if s.Active == Builtin && s.SettingsHash != "" {
		s.current = builtinHost()
		s.current.Revision = s.Revision
	}
	if s.current != nil && s.SettingsHash != "" {
		r, err := s.runtime(s.current, nil, &themecatalog.Update{})
		if err != nil || r.SettingsHash != s.SettingsHash {
			s.current = nil
			s.status.Error = "settings"
		} else if _, err := s.checkAssets(r); err != nil {
			s.current = nil
			s.status.Error = "activePlugin"
		} else {
			s.current.Settings = json.RawMessage(r.SettingsJSON)
			s.current.PublishedSlots = json.RawMessage(r.SlotsJSON)
		}
	}
	if (s.Active != Builtin || s.SettingsHash != "") && s.current == nil {
		s.Fallback = true
		if s.status.Error != "settings" && s.status.Error != "activePlugin" {
			s.status.Error = "active"
		}
		if old != nil {
			s.current = old.current
			s.status.Revision = old.status.Revision
			s.status.SettingsHash = old.status.SettingsHash
		}
	}
}
