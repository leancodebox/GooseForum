package sitebundle

import (
	"context"
	"errors"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"gorm.io/gorm"
)

// Status is immutable after publication and can be read by the heartbeat without I/O.
type Status struct {
	Generation uint64   `json:"generation"`
	Target     uint64   `json:"target"`
	Revision   uint64   `json:"revision"`
	ID         string   `json:"id"`
	Version    string   `json:"version,omitempty"`
	Digest     string   `json:"digest"`
	Ready      int      `json:"ready"`
	Total      int      `json:"total"`
	Error      string   `json:"error,omitempty"`
	Missing    []string `json:"missing,omitempty"`
}

func (s *Status) observe(next *snapshot) {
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

func (m *Manager) syncPackages(ctx context.Context, s, old *snapshot) {
	// Prioritize the active theme when rebuilding an empty local cache.
	for _, active := range []bool{true, false} {
		for _, p := range s.Packages {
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
			if active {
				s.current = b
			}
		}
	}
	if s.Active != Builtin && s.current == nil {
		s.Fallback = true
		s.status.Error = "active"
		if old != nil {
			s.current = old.current
			s.status.Revision = old.status.Revision
		}
	}
}
