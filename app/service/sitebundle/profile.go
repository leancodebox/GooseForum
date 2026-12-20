package sitebundle

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

type Profile struct {
	Digest     string          `json:"digest"`
	Generation uint64          `json:"generation"`
	Revision   uint64          `json:"revision"`
	Active     bool            `json:"active"`
	Fields     []Field         `json:"fields"`
	Values     json.RawMessage `json:"values"`
}

func (m *Manager) Profile(digest string) (Profile, error) {
	s := m.live.Load()
	b, err := m.open(s.Catalog, digest)
	if err != nil || b == nil || len(b.Fields) == 0 || s.Fallback {
		return Profile{}, ErrInvalid
	}
	values, err := s.profileValues(b)
	if err != nil {
		return Profile{}, err
	}
	data, err := json.Marshal(compatibleValues(b.Fields, values))
	if err != nil {
		return Profile{}, err
	}
	profile := Profile{Digest: digest, Generation: s.Generation, Revision: s.Revision, Active: digest == s.Active, Fields: b.Fields, Values: data}
	row, err := themecatalog.Read()
	if err != nil {
		return Profile{}, err
	}
	if row.Generation != s.Generation {
		return Profile{}, themecatalog.ErrConflict
	}
	return profile, nil
}

// The existing primary key is a 64-character digest. Use a stable, namespaced
// key for all versions; legacy rows stay readable until the first shared save.
func profileKey(id string) string { return hash("theme:" + id) }

func (s *snapshot) profileValues(b *Bundle) (Values, error) {
	legacy := b.Digest
	if !s.Fallback && s.current != nil && s.current.ID == b.ID {
		legacy = s.current.Digest
	}
	raw, err := themecatalog.Values(profileKey(b.ID), legacy)
	if err != nil {
		return nil, err
	}
	var values Values
	if json.Unmarshal([]byte(raw), &values) != nil || values == nil {
		return nil, ErrInvalid
	}
	return values, nil
}

func compatibleValues(to []Field, inputs Values) Values {
	out := Values{}
	for _, f := range to {
		v, exists := inputs[f.Key]
		if !exists {
			continue
		}
		if _, err := resolve([]Field{f}, Values{f.Key: v}, "", map[string]string{}); err == nil {
			out[f.Key] = v
		}
	}
	return out
}

func SaveProfile(ctx context.Context, userID, generation uint64, digest string, values Values, ready ReleaseReady) (Catalog, error) {
	if values == nil {
		return Catalog{}, ErrInvalid
	}
	if err := Site.commit(ctx, userID, generation, "save", digest, nil, values, ready); err != nil {
		return Catalog{}, err
	}
	_ = changes.Changed(ctx)
	return Site.Overview(), nil
}

func hash(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

type runtimeConfig struct {
	SettingsJSON, SlotsJSON, SettingsHash string
}

func (s *snapshot) runtime(b *Bundle, values Values, u *themecatalog.Update) (runtimeConfig, error) {
	r := runtimeConfig{SettingsJSON: "{}"}
	if b == nil {
		return r, nil
	}
	if b.InvalidFields {
		return r, ErrInvalid
	}
	if len(b.Fields) > 0 {
		var err error
		if values == nil {
			values, err = s.profileValues(b)
			if err != nil {
				return r, err
			}
		}
		r.SettingsJSON, err = settings(b.Fields, compatibleValues(b.Fields, values))
		if err != nil {
			return r, err
		}
		r.SettingsHash = hash(r.SettingsJSON)
	}
	err := s.prepareSlots(b, &r, u)
	return r, err
}

func (s *snapshot) publish(m *Manager, action, digest string, values Values, u *themecatalog.Update, ready ReleaseReady) error {
	b, err := m.open(s.Catalog, digest)
	if err != nil {
		return err
	}
	// Pin the old version's values before changing the legacy lookup target.
	if action == "activate" && b != nil && !s.Fallback && s.current != nil && s.current.ID == b.ID && digest != s.Active {
		values, err = s.profileValues(b)
		if err != nil {
			return err
		}
		data, err := json.Marshal(values)
		if err != nil {
			return err
		}
		u.Profile = &themecatalog.Profile{Digest: profileKey(b.ID), ValuesJSON: string(data)}
	}
	if action == "save" {
		if s.Fallback || b == nil || len(b.Fields) == 0 || values == nil {
			return themecatalog.ErrConflict
		}
		if _, err := settings(b.Fields, values); err != nil {
			return err
		}
		stored, err := s.profileValues(b)
		if err != nil {
			return err
		}
		// Only omission of a visible key means reset. Other versions may
		// declare a different type or constraint under the same key.
		visible := compatibleValues(b.Fields, stored)
		merged := make(Values, len(stored))
		for key, v := range stored {
			if _, ok := visible[key]; !ok {
				merged[key] = v
			}
		}
		for key, v := range values {
			merged[key] = v
		}
		values = merged
		data, err := json.Marshal(values)
		if err != nil || len(data) > maxSettings {
			return ErrInvalid
		}
		old, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		if string(old) != string(data) {
			u.Profile = &themecatalog.Profile{Digest: profileKey(b.ID), ValuesJSON: string(data)}
		}
		for i, p := range s.Packages {
			if p.ID != b.ID || !p.HasFields || p.Digest == digest {
				continue
			}
			if sibling, err := m.open(s.Catalog, p.Digest); err == nil {
				_, err = settings(sibling.Fields, compatibleValues(sibling.Fields, values))
				s.Packages[i].NeedsSetup = err != nil
			}
		}
		if s.current == nil || b.ID != s.current.ID {
			return nil
		}
		if digest != s.Active {
			digest = s.Active
			b, err = m.open(s.Catalog, digest)
			if err != nil {
				return err
			}
		}
	}
	if b == nil {
		b = builtinHost()
	}
	r, err := s.runtime(b, values, u)
	if err != nil {
		return err
	}
	if action != "activate" && r.SettingsHash == s.SettingsHash {
		return nil
	}
	required, err := s.checkAssets(r)
	if err != nil {
		return err
	}
	if b != nil && ready != nil && !ready(s.Generation, digest, len(b.Fields) > 0 || action == "plugins" || len(required) > 0, required) {
		// A newer catalog on a peer also makes this generation look unready.
		if err := checkGeneration(s.Generation); err != nil {
			return err
		}
		return ErrPluginPending
	}
	if digest == Builtin && r.SlotsJSON == "" {
		b = nil
	}
	s.Revision++
	s.Active, s.current, s.SettingsHash, s.Fallback = digest, b, r.SettingsHash, false
	if b != nil {
		b.Revision = s.Revision
		b.Settings = json.RawMessage(r.SettingsJSON)
		b.PublishedSlots = json.RawMessage(r.SlotsJSON)
	}
	return nil
}
