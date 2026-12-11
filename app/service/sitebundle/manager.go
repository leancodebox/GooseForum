package sitebundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

const Builtin = "default"

var ErrInvalid = errors.New("invalid theme package")

type Package struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

type Catalog struct {
	Generation uint64    `json:"generation"`
	Revision   uint64    `json:"revision"`
	Active     string    `json:"active"`
	Previous   string    `json:"previous"`
	Fallback   bool      `json:"fallback,omitempty"`
	Packages   []Package `json:"packages"`
}

type snapshot struct {
	Catalog
	current, previous *Bundle
}

type Manager struct {
	dir  string
	mu   sync.Mutex
	live atomic.Pointer[snapshot]
}

var Site Manager

func Initialize() error {
	Site.dir = preferences.GetString("resource.themeDir", "storage/site-themes")
	return Site.load(preferences.GetString("resource.siteTheme", ""))
}

func (m *Manager) load(configured string) error {
	row, err := themecatalog.Read()
	if err != nil {
		return err
	}
	s := &snapshot{Catalog: Catalog{Active: Builtin, Packages: []Package{}}}
	if row.Generation != 0 {
		if err = json.Unmarshal([]byte(row.Catalog), &s.Catalog); err != nil {
			return err
		}
		s.Generation = row.Generation
		s.current, err = m.open(s.Catalog, s.Active)
		s.Fallback = err != nil
		if err != nil {
			slog.Error("site theme unavailable, using default", "err", err)
		}
		if s.Previous != "" {
			s.previous, _ = m.open(s.Catalog, s.Previous)
		}
	} else if configured != "" {
		file, err := os.Open(configured)
		if err == nil {
			defer file.Close()
			s.current, err = m.install(s, file)
			if err == nil {
				s.Active = s.current.Digest
			}
		}
		if err != nil {
			slog.Error("configured theme unavailable, using default", "err", err)
		}
	}
	m.live.Store(s)
	return nil
}

func (m *Manager) Current() *Bundle {
	if s := m.live.Load(); s != nil {
		return s.current
	}
	return nil
}

func (m *Manager) Overview() Catalog {
	return m.live.Load().Catalog
}

func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s := m.live.Load(); s != nil {
		for _, b := range []*Bundle{s.current, s.previous} {
			if b != nil && strings.HasPrefix(r.URL.Path, b.Prefix) {
				b.ServeHTTP(w, r)
				return
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	http.NotFound(w, r)
}

func (m *Manager) open(c Catalog, digest string) (*Bundle, error) {
	if digest == Builtin {
		return nil, nil
	}
	if !slices.ContainsFunc(c.Packages, func(p Package) bool { return p.Digest == digest }) {
		return nil, ErrInvalid
	}
	if raw, err := hex.DecodeString(digest); err != nil || len(raw) != sha256.Size {
		return nil, ErrInvalid
	}
	dir := filepath.Join(m.dir, digest)
	b, err := readBundle(dir, digest)
	// Upgrade a ZIP-only installation on first use, including a rollback target.
	if errors.Is(err, os.ErrNotExist) {
		legacy, openErr := os.Open(dir + ".zip")
		if openErr != nil {
			return nil, ErrInvalid
		}
		defer legacy.Close()
		b, err = m.unpack(legacy, c, digest)
	}
	if err != nil {
		return nil, ErrInvalid
	}
	b.Revision = c.Revision
	return b, nil
}

func (m *Manager) unpack(reader io.Reader, c Catalog, expected string) (*Bundle, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxSize+1))
	if err != nil || len(data) > MaxSize {
		return nil, ErrInvalid
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if expected != "" && digest != expected {
		return nil, ErrInvalid
	}
	dir := filepath.Join(m.dir, digest)
	b, err := readBundle(dir, digest)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var stage string
	if err != nil {
		if err = os.MkdirAll(m.dir, 0750); err != nil {
			return nil, err
		}
		stage, err = os.MkdirTemp(m.dir, ".install-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(stage)
		if err = extract(data, stage); err != nil {
			return nil, err
		}
		b, err = readBundle(stage, digest)
		if err != nil {
			return nil, ErrInvalid
		}
	}
	for _, p := range c.Packages {
		if p.ID == b.ID && p.Version == b.Version && p.Digest != digest {
			return nil, themecatalog.ErrConflict
		}
	}
	if stage != "" {
		if err = os.Chmod(stage, 0750); err != nil {
			return nil, err
		}
		if err = os.Rename(stage, dir); err != nil {
			// Another instance may have installed the same digest on the shared volume.
			if existing, loadErr := readBundle(dir, digest); loadErr == nil {
				return existing, nil
			}
			return nil, err
		}
		b.dir = dir
	}
	return b, nil
}

func (m *Manager) install(s *snapshot, reader io.Reader) (*Bundle, error) {
	b, err := m.unpack(reader, s.Catalog, "")
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(s.Packages, func(p Package) bool { return p.Digest == b.Digest }) {
		s.Packages = append(s.Packages, Package{ID: b.ID, Name: b.Name, Version: b.Version, Digest: b.Digest})
	}
	return b, nil
}

func (m *Manager) Change(generation uint64, action, digest string, upload io.Reader) (Catalog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := *m.live.Load()
	if generation != next.Generation {
		return Catalog{}, themecatalog.ErrConflict
	}
	next.Packages = slices.Clone(next.Packages)
	switch action {
	case "install":
		if upload == nil {
			return Catalog{}, ErrInvalid
		}
		if _, err := m.install(&next, upload); err != nil {
			return Catalog{}, err
		}
	case "remove":
		if digest == next.Active || digest == next.Previous || digest == Builtin {
			return Catalog{}, themecatalog.ErrConflict
		}
		index := slices.IndexFunc(next.Packages, func(p Package) bool { return p.Digest == digest })
		if index < 0 {
			return Catalog{}, ErrInvalid
		}
		next.Packages = slices.Delete(next.Packages, index, index+1)
	case "activate", "rollback":
		if action == "rollback" && (digest == "" || digest != next.Previous) {
			return Catalog{}, themecatalog.ErrConflict
		}
		next.Revision++
		candidate, err := m.open(next.Catalog, digest)
		if err != nil {
			return Catalog{}, err
		}
		if next.Fallback {
			next.Previous, next.previous = Builtin, nil
			if digest == Builtin {
				next.Previous = ""
			}
		} else if digest != next.Active {
			next.Previous, next.previous = next.Active, next.current
		}
		next.Active, next.current = digest, candidate
		next.Fallback = false
	default:
		return Catalog{}, ErrInvalid
	}
	next.Generation++
	// Fallback describes this process, not the requested release.
	stored := next.Catalog
	stored.Fallback = false
	data, err := json.Marshal(stored)
	if err != nil {
		return Catalog{}, err
	}
	if err = themecatalog.Save(generation, string(data)); err != nil {
		return Catalog{}, err
	}
	m.live.Store(&next)
	return next.Catalog, nil
}
