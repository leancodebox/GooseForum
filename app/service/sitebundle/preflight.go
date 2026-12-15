package sitebundle

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

type Inspection struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Version    string   `json:"version"`
	Digest     string   `json:"digest"`
	Generation uint64   `json:"generation"`
	About      *About   `json:"about,omitempty"`
	Slots      []string `json:"slots,omitempty"`
	Theme      string   `json:"theme,omitempty"`
	Contract   int      `json:"contract,omitempty"`
	Block      string   `json:"block,omitempty"`
	Warning    string   `json:"warning,omitempty"`
}

func ReadArchive(file io.Reader, expected string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, MaxSize+1))
	if err != nil || len(data) > MaxSize || len(data) == 0 || expected != "" && hash(string(data)) != expected {
		return nil, ErrInvalid
	}
	return data, nil
}

func (m *Manager) Inspect(kind, target string, data []byte) (Inspection, error) {
	s := m.live.Load()
	out := Inspection{Generation: s.Generation, Digest: hash(string(data))}
	dir, err := os.MkdirTemp("", "goose-check-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(dir)
	tmp := Manager{dir: dir}
	root := filepath.Join(dir, out.Digest)
	if kind != "plugin" && kind != "theme" || len(data) > MaxSize {
		return out, ErrInvalid
	}
	if err = os.Mkdir(root, 0700); err != nil {
		return out, err
	}
	if err = extract(data, root, kind+".json"); err != nil {
		return out, ErrInvalid
	}
	out.About = tmp.about(out.Digest)
	if out.About != nil {
		out.About.Cover = ""
		out.About.Slots = nil
	}
	if kind == "theme" {
		b, err := readBundle(root, out.Digest)
		if err != nil || b.InvalidFields || b.InvalidSlots {
			return out, ErrInvalid
		}
		out.Name, out.ID, out.Version = b.Name, b.ID, b.Version
		for _, slot := range b.Slots {
			out.Slots = append(out.Slots, slot.Name)
		}
		if _, err = settings(b.Fields, nil); err != nil {
			out.Warning = "themeSetup"
		}
		for _, old := range s.Packages {
			if old.Digest == out.Digest {
				if old.Shared {
					out.Block = "pkgInstalled"
				} else {
					out.Warning = "themeLegacy"
				}
			} else if old.ID == b.ID && old.Version == b.Version {
				out.Block = "pkgConflict"
			}
		}
	} else {
		p, err := readPlugin(root, out.Digest)
		if err != nil {
			return out, err
		}
		out.Name, out.ID, out.Version = p.Name, p.ID, p.Version
		out.Theme, out.Contract, out.Slots = p.Theme, p.Contract, []string{p.Slot}
		b, err := m.open(s.Catalog, target)
		if err != nil || b == nil || b.InvalidSlots {
			return out, ErrInvalid
		}
		if b.ID != p.Theme {
			out.Block = "pluginTheme"
			return out, nil
		}
		var store pluginStore
		view, err := store.load(b, s.Generation)
		if err != nil {
			return out, err
		}
		if err = store.install(b, p); errors.Is(err, themecatalog.ErrConflict) {
			out.Block = "pkgConflict"
		} else if err != nil {
			return out, err
		} else if len(view.Packages) == len(store.Packages) {
			out.Block = "pkgInstalled"
		}
		out.Warning = "pluginSlot"
		for _, slot := range b.Slots {
			if slot.ID == p.Slot {
				out.Warning = ""
				if slot.Contract != p.Contract {
					out.Warning = "pluginContract"
				}
			}
		}
	}
	return out, nil
}

type Preview struct {
	Digest   string          `json:"digest"`
	Settings json.RawMessage `json:"settings"`
	Slots    json.RawMessage `json:"slots"`
}

func preview(b *Bundle) Preview {
	if b == nil {
		return Preview{Digest: Builtin}
	}
	// An empty stored slots string is not a JSON value. The API uses null.
	slots := b.PublishedSlots
	if len(slots) == 0 {
		slots = nil
	}
	return Preview{b.Digest, b.Settings, slots}
}

type ChangeCheck struct {
	Before   Preview `json:"before"`
	After    Preview `json:"after"`
	Pending  bool    `json:"pending"`
	Revision uint64  `json:"revision"`
}

// Build a candidate on a private copy. No Save, live.Store or broadcast.
func (m *Manager) Check(generation uint64, action, digest string, previous *uint64, ready ReleaseReady) (ChangeCheck, error) {
	s := *m.live.Load()
	var out ChangeCheck
	if action != "activate" && action != "rollback" {
		return out, ErrInvalid
	}
	if generation != s.Generation || action == "rollback" && (digest == "" || digest != s.Previous || s.PreviousRevision != nil && (previous == nil || *previous != *s.PreviousRevision)) {
		return out, themecatalog.ErrConflict
	}
	out.Before = preview(s.current)
	var update themecatalog.Update
	// Keep the preview available when a peer is still syncing.
	inspect := func(gen uint64, digest string, profiles bool, plugins []string) bool {
		out.Pending = ready != nil && !ready(gen, digest, profiles, plugins)
		return true
	}
	if err := s.publish(m, action, digest, nil, &update, inspect); err != nil {
		return out, err
	}
	// A peer may have committed while this node was building the candidate.
	if err := checkGeneration(generation); err != nil {
		return out, err
	}
	out.After = preview(s.current)
	out.Revision = s.Revision
	return out, nil
}
