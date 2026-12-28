package frameservice

import (
	"crypto/rand"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/models/forum/avatarframes"
)

type Change struct {
	Code      string     `json:"code"`
	UserID    uint64     `json:"userId"`
	Reason    string     `json:"reason"`
	ExpiresAt *time.Time `json:"expiresAt"`
	RevokeID  uint64     `json:"revokeId"`
}

var invalid = errors.New("invalid avatar frame")

func Apply(actor uint64, c Change) error {
	if c.RevokeID != 0 {
		return avatarframes.Revoke(c.RevokeID, actor)
	}
	c.Reason = strings.TrimSpace(c.Reason)
	now := time.Now()
	if c.UserID == 0 || c.Code == "" || utf8.RuneCountInString(c.Reason) > 255 || (c.ExpiresAt != nil && !c.ExpiresAt.After(now)) {
		return invalid
	}
	return avatarframes.Give(avatarframes.Grant{UserID: c.UserID, Code: c.Code, Reason: c.Reason, GrantedBy: actor, GrantedAt: now, ExpiresAt: c.ExpiresAt})
}

func Save(f avatarframes.Frame) error {
	if f.Code != "" {
		return avatarframes.Toggle(f.Code, f.Enabled)
	}
	f.Name = strings.TrimSpace(f.Name)
	u, err := url.Parse(f.URL)
	if err != nil || len(f.URL) > 1024 || strings.Contains(f.URL, "\\") || f.Name == "" || utf8.RuneCountInString(f.Name) > 80 {
		return invalid
	}
	if !((u.Scheme == "https" || u.Scheme == "http") && u.Host != "" || strings.HasPrefix(f.URL, "/file/img/")) {
		return invalid
	}
	f.Code = "custom-" + rand.Text()
	return avatarframes.Create(f)
}

type Wardrobe struct {
	Frames []avatarframes.Frame `json:"frames"`
	Grants []avatarframes.Grant `json:"grants"`
}

func Mine(uid uint64) (Wardrobe, error) {
	grants, err := avatarframes.Owned(uid)
	if err != nil {
		return Wardrobe{}, err
	}
	frames, err := avatarframes.List()
	out := Wardrobe{Frames: []avatarframes.Frame{}, Grants: grants}
	for _, f := range frames {
		if f.Enabled {
			out.Frames = append(out.Frames, f)
		}
	}
	return out, err
}
