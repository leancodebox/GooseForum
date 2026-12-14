package sitebundle

import (
	"bytes"
	"context"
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
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

const Builtin = "default"

var ErrInvalid = errors.New("invalid theme package")

type Package struct {
	HasSlots      bool   `json:"hasSlots,omitempty"`
	HasFields     bool   `json:"hasFields,omitempty"`
	NeedsSetup    bool   `json:"needsSetup,omitempty"`
	InvalidFields bool   `json:"invalidFields,omitempty"`
	Shared        bool   `json:"shared,omitempty"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	Digest        string `json:"digest"`
}

type Catalog struct {
	PreviousRevision *uint64   `json:"previousRevision,omitempty"`
	SettingsHash     string    `json:"settingsHash,omitempty"`
	Generation       uint64    `json:"generation"`
	Revision         uint64    `json:"revision"`
	Active           string    `json:"active"`
	Previous         string    `json:"previous"`
	Fallback         bool      `json:"fallback,omitempty"`
	Packages         []Package `json:"packages"`
}

type snapshot struct {
	Catalog
	current *Bundle
	status  Status
}

type Manager struct {
	dir  string
	mu   sync.Mutex
	live atomic.Pointer[snapshot]
}

var Site Manager
var changes = configbroadcast.NewWithTimeout("siteTheme.changed", Site.reload, 45*time.Second)

func Initialize(ctx context.Context) error {
	Site.dir = preferences.GetString("resource.themeDir", "storage/site-themes")
	return changes.Start(ctx, nil)
}

func (m *Manager) reload(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.live.Load()
	row, err := themecatalog.Read()
	if err != nil {
		if old != nil {
			stale := *old
			stale.status.Error = "catalog"
			m.live.Store(&stale)
		}
		return err
	}
	if old != nil && row.Generation < old.Generation {
		return nil
	}
	s := &snapshot{Catalog: Catalog{Active: Builtin, Packages: []Package{}}}
	if row.Generation != 0 {
		if err = json.Unmarshal([]byte(row.Catalog), &s.Catalog); err != nil {
			return err
		}
		s.Generation = row.Generation
		m.syncPackages(ctx, s, old)
	} else if configured := preferences.GetString("resource.siteTheme", ""); configured != "" {
		if old != nil && old.current != nil && old.status.Error == "" {
			return nil
		}
		file, err := os.Open(configured)
		if err == nil {
			defer file.Close()
			s.current, err = m.install(s, file)
			if err == nil {
				s.Active = s.current.Digest
				if len(s.current.Fields) > 0 {
					if data, e := settings(s.current.Fields, nil); e == nil {
						s.current.Settings = json.RawMessage(data)
						s.SettingsHash = hash(data)
					}
				}
			}
		}
		if err != nil {
			s.status.Error = "configured"
			slog.Error("configured theme unavailable, using default", "err", err)
		}
	}
	s.status.observe(s)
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
		if s.current != nil && strings.HasPrefix(r.URL.Path, s.current.Prefix) {
			s.current.ServeHTTP(w, r)
			return
		}
		// Another node may already have emitted HTML for a staged release.
		digest, _, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/site-assets/"), "/")
		if ok && validDigest(digest) && (slices.Contains(s.status.PluginAssets, digest) || slices.ContainsFunc(s.Packages, func(p Package) bool { return p.Digest == digest })) {
			b := Bundle{Prefix: "/site-assets/" + digest + "/", dir: filepath.Join(m.dir, digest)}
			b.ServeHTTP(w, r)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	http.NotFound(w, r)
}

func validDigest(digest string) bool {
	raw, err := hex.DecodeString(digest)
	return err == nil && len(raw) == sha256.Size
}

func (m *Manager) open(c Catalog, digest string) (*Bundle, error) {
	if digest == Builtin {
		return nil, nil
	}
	if !slices.ContainsFunc(c.Packages, func(p Package) bool { return p.Digest == digest }) {
		return nil, ErrInvalid
	}
	if !validDigest(digest) {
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
		if err = extract(data, stage, "theme.json"); err != nil {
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
			// Replace an incomplete cache only after validating the entire download.
			if err := replaceCache(stage, dir); err != nil {
				return nil, err
			}
		}
		b.dir = dir
	}
	return b, nil
}

func replaceCache(stage, dir string) error {
	backup := stage + ".broken"
	if err := os.Rename(dir, backup); err != nil {
		return err
	}
	if err := os.Rename(stage, dir); err != nil {
		return errors.Join(err, os.Rename(backup, dir))
	}
	if err := os.RemoveAll(backup); err != nil {
		slog.Warn("remove damaged theme cache", "err", err)
	}
	return nil
}

func (m *Manager) install(s *snapshot, reader io.Reader) (*Bundle, error) {
	b, err := m.unpack(reader, s.Catalog, "")
	if err != nil {
		return nil, err
	}
	if b.InvalidFields || b.InvalidSlots {
		return nil, ErrInvalid
	}
	if !slices.ContainsFunc(s.Packages, func(p Package) bool { return p.Digest == b.Digest }) {
		p := Package{ID: b.ID, Name: b.Name, Version: b.Version, Digest: b.Digest}
		p.describe(b)
		s.Packages = append(s.Packages, p)
	}
	return b, nil
}

func Change(ctx context.Context, userID, generation uint64, action, digest string, upload io.Reader, ready ReleaseReady) (Catalog, error) {
	err := Site.commit(ctx, userID, generation, action, digest, upload, nil, ready)
	if err != nil {
		return Catalog{}, err
	}
	// The commit is durable. A missed notification is repaired by reconciliation.
	_ = changes.Changed(ctx)
	return Site.Overview(), nil
}

func checkGeneration(generation uint64) error {
	row, err := themecatalog.Read()
	if err != nil {
		return err
	}
	if row.Generation != generation {
		return themecatalog.ErrConflict
	}
	return nil
}

func (m *Manager) commit(ctx context.Context, userID, generation uint64, action, digest string, upload io.Reader, values Values, ready ReleaseReady) error {
	var update themecatalog.Update
	m.mu.Lock()
	defer m.mu.Unlock()
	next := *m.live.Load()
	if generation != next.Generation {
		return themecatalog.ErrConflict
	}
	next.Packages = slices.Clone(next.Packages)
	switch action {
	case "install":
		if upload == nil {
			return ErrInvalid
		}
		data, err := io.ReadAll(io.LimitReader(upload, MaxSize+1))
		if err != nil || len(data) > MaxSize {
			return ErrInvalid
		}
		b, err := m.install(&next, bytes.NewReader(data))
		if err != nil {
			return err
		}
		if err = storeArchive(ctx, userID, b.Digest, data); err != nil {
			return err
		}
		for i := range next.Packages {
			if next.Packages[i].Digest == b.Digest {
				next.Packages[i].Shared = true
			}
		}
	case "remove":
		if digest == next.Active || digest == next.Previous || digest == Builtin {
			return themecatalog.ErrConflict
		}
		index := slices.IndexFunc(next.Packages, func(p Package) bool { return p.Digest == digest })
		if index < 0 {
			return ErrInvalid
		}
		next.Packages = slices.Delete(next.Packages, index, index+1)
		update.Remove = digest
	case "activate", "rollback", "save", "publish":
		if action == "rollback" && (digest == "" || digest != next.Previous) {
			return themecatalog.ErrConflict
		}
		if err := next.publish(m, action, digest, values, &update, ready); err != nil {
			return err
		}
		if update.Profile == nil && len(update.Releases) == 0 {
			return checkGeneration(generation)
		}
		for i, p := range next.Packages {
			if p.Digest == digest {
				next.Packages[i].NeedsSetup = false
			}
		}
	default:
		return ErrInvalid
	}
	if generation == 0 && next.SettingsHash != "" && len(update.Releases) == 0 {
		initial, err := next.release()
		if err != nil {
			return err
		}
		update.Releases = []themecatalog.Release{initial}
	}
	next.Generation++
	return m.persist(&next, generation, update)
}

func (m *Manager) persist(next *snapshot, generation uint64, update themecatalog.Update) error {
	// Fallback describes this process, not the requested release.
	stored := next.Catalog
	stored.Fallback = false
	data, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if err = update.Save(generation, string(data)); err != nil {
		return err
	}
	next.status.observe(next)
	m.live.Store(next)
	return nil
}
