package sitebundle

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

type Profile struct {
	Digest     string          `json:"digest"`
	Generation uint64          `json:"generation"`
	Revision   uint64          `json:"revision"`
	Active     bool            `json:"active"`
	Fields     []Field         `json:"fields"`
	Values     json.RawMessage `json:"values"`
	CopyFrom   string          `json:"copyFrom,omitempty"`
	Compatible Values          `json:"compatible,omitempty"`
}

func (m *Manager) Profile(digest string) (Profile, error) {
	s := m.live.Load()
	b, err := m.open(s.Catalog, digest)
	if err != nil || b == nil || len(b.Fields) == 0 || s.Fallback {
		return Profile{}, ErrInvalid
	}
	values, err := themecatalog.Values(digest)
	if err != nil {
		return Profile{}, err
	}
	profile := Profile{Digest: digest, Generation: s.Generation, Revision: s.Revision, Active: digest == s.Active, Fields: b.Fields, Values: json.RawMessage(values)}
	if values == "{}" && !profile.Active && s.current != nil && s.current.ID == b.ID {
		source, err := themecatalog.Values(s.Active)
		if err != nil {
			return Profile{}, err
		}
		var inputs Values
		if err = json.Unmarshal([]byte(source), &inputs); err != nil {
			return Profile{}, err
		}
		profile.CopyFrom = s.current.Version
		profile.Compatible = compatibleValues(s.current.Fields, b.Fields, inputs)
	}
	row, err := themecatalog.Read()
	if err != nil {
		return Profile{}, err
	}
	if row.Generation != s.Generation {
		return Profile{}, themecatalog.ErrConflict
	}
	return profile, nil
}

func compatibleValues(from, to []Field, inputs Values) Values {
	out := Values{}
	for _, f := range to {
		v, exists := inputs[f.Key]
		if !exists || !slices.ContainsFunc(from, func(old Field) bool { return old.Key == f.Key && old.Type == f.Type }) {
			continue
		}
		if _, err := resolve([]Field{f}, Values{f.Key: v}, "", map[string]string{}); err == nil {
			out[f.Key] = v
		}
	}
	return out
}

func SaveProfile(ctx context.Context, userID, generation uint64, mode, digest string, values Values, ready ReleaseReady) (Catalog, error) {
	if mode != "publish" && mode != "save" || values == nil {
		return Catalog{}, ErrInvalid
	}
	if err := Site.commit(ctx, userID, generation, mode, digest, nil, values, ready); err != nil {
		return Catalog{}, err
	}
	_ = changes.Changed(ctx)
	return Site.Overview(), nil
}

func hash(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

func (s *snapshot) release() (themecatalog.Release, error) {
	// A theme configured in TOML predates the first durable catalog.
	if s.Generation == 0 && s.SettingsHash != "" && s.current != nil {
		return themecatalog.Release{Digest: s.Active, SettingsJSON: string(s.current.Settings), ValuesJSON: "{}", SettingsHash: s.SettingsHash}, nil
	}
	if s.SettingsHash == "" {
		return themecatalog.Release{Revision: s.Revision, Digest: s.Active, SettingsJSON: "{}", ValuesJSON: "{}"}, nil
	}
	r, err := themecatalog.Published(s.Revision)
	if err != nil {
		return r, err
	}
	if r.Digest != s.Active || !validRelease(r) || r.SettingsHash != s.SettingsHash {
		return r, ErrInvalid
	}
	return r, nil
}

func validRelease(r themecatalog.Release) bool {
	return json.Valid([]byte(r.SettingsJSON)) && json.Valid([]byte(r.ValuesJSON)) && (r.SettingsHash == releaseHash(r) || r.SettingsHash == "" && r.SettingsJSON == "{}" && r.SlotsJSON == "")
}

func (s *snapshot) publish(m *Manager, action, digest string, values Values, u *themecatalog.Update, ready ReleaseReady) error {
	b, err := m.open(s.Catalog, digest)
	if err != nil {
		return err
	}
	editing := action == "save" || action == "publish"
	if editing && (s.Fallback || b == nil || len(b.Fields) == 0 || (action == "publish") != (digest == s.Active)) {
		return themecatalog.ErrConflict
	}
	r := themecatalog.Release{Digest: digest, SettingsJSON: "{}", ValuesJSON: "{}"}
	rollback := action == "rollback" && s.PreviousRevision != nil
	var stored string
	if rollback {
		r, err = themecatalog.Published(*s.PreviousRevision)
		if err != nil {
			return err
		}
		if !validRelease(r) || r.Digest != digest {
			return ErrInvalid
		}
		if b != nil && len(b.Fields) > 0 {
			u.Profile = &themecatalog.Profile{Digest: digest, ValuesJSON: r.ValuesJSON}
		}
	} else if b != nil && len(b.Fields) > 0 {
		stored, err = themecatalog.Values(digest)
		if err != nil {
			return err
		}
		if editing {
			input, err := json.Marshal(values)
			if err != nil || len(input) > maxSettings {
				return ErrInvalid
			}
			r.ValuesJSON = string(input)
			u.Profile = &themecatalog.Profile{Digest: digest, ValuesJSON: r.ValuesJSON}
		} else {
			r.ValuesJSON = stored
			if err = json.Unmarshal([]byte(stored), &values); err != nil {
				return err
			}
		}
		r.SettingsJSON, err = settings(b.Fields, values)
		if err != nil {
			return err
		}
		r.SettingsHash = hash(r.SettingsJSON)
	} else if b != nil && b.InvalidFields {
		return ErrInvalid
	}

	if action != "save" {
		if err := s.prepareSlots(b, &r, u, rollback); err != nil {
			return err
		}
	}
	if action == "plugins" && s.SettingsHash == "" && r.SlotsJSON == "" && r.SettingsJSON == "{}" {
		return nil
	}
	if action == "save" || ((action == "publish" || action == "plugins") && r.SettingsHash == s.SettingsHash) {
		if stored == r.ValuesJSON {
			u.Profile = nil
		}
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
	if !s.Fallback {
		old, err := s.release()
		if err != nil {
			return err
		}
		s.Previous = old.Digest
		s.PreviousRevision = &old.Revision
		u.Releases = append(u.Releases, old)
	} else {
		s.PreviousRevision = nil
		s.Previous = Builtin
		if digest == Builtin {
			s.Previous = ""
		}
	}
	s.Revision++
	r.Revision = s.Revision
	u.Releases = append(u.Releases, r)
	s.Active, s.current, s.SettingsHash, s.Fallback = digest, b, r.SettingsHash, false
	if b != nil {
		b.Revision = s.Revision
		b.Settings = json.RawMessage(r.SettingsJSON)
		b.PublishedSlots = json.RawMessage(r.SlotsJSON)
	}
	return nil
}
