package rolemanagementservice

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/models/forum/adminwrite"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

var ErrProtected = errors.New("protected role")
var ErrInvalid = errors.New("invalid role")

type Change struct {
	Id          uint64
	Name        string
	Permissions []uint64
	Delete      bool
}

func Save(actorID uint64, id uint64, name string, permissions []uint64) error {
	return change(actorID, Change{Id: id, Name: name, Permissions: permissions})
}
func Delete(actorID, id uint64) error { return change(actorID, Change{Id: id, Delete: true}) }

func change(actorID uint64, change Change) error {
	id, members, err := apply(actorID, change, time.Now())
	if err != nil {
		return err
	}
	permission.InvalidateRole(id)
	for _, member := range members {
		userservice.InvalidateUserCaches(member)
	}
	return nil
}

func apply(actorID uint64, change Change, now time.Time) (uint64, []uint64, error) {
	change.Name = strings.TrimSpace(change.Name)
	next := map[uint64]bool{}
	if change.Delete {
		if change.Id == 0 {
			return 0, nil, ErrInvalid
		}
	} else {
		if change.Name == "" || utf8.RuneCountInString(change.Name) > 255 || len(change.Permissions) == 0 || len(change.Permissions) > 100 {
			return 0, nil, ErrInvalid
		}
		for _, id := range change.Permissions {
			if id > permission.SiteManager.Id() {
				return 0, nil, ErrInvalid
			}
			next[id] = true
		}
	}
	cmd := adminwrite.RoleChange{Id: change.Id, Name: change.Name, Permissions: next, Delete: change.Delete}
	id, members, err := adminwrite.ChangeRole(actorID, permission.Admin.Id(), cmd, now, func(p adminwrite.Policy) error {
		actor := p.Actor
		if actor.Id == 0 {
			return ErrProtected
		}
		permissions := p.Permissions
		owned := permissions[actor.RoleId]
		actorAdmin := owned[permission.Admin.Id()]
		if actor.EffectiveRestriction(now) != users.RestrictionNormal || !actorAdmin && !owned[permission.RoleManager.Id()] {
			return ErrProtected
		}
		current := permissions[change.Id]
		if !actorAdmin {
			for _, set := range []map[uint64]bool{current, next} {
				for id := range set {
					if !owned[id] {
						return ErrProtected
					}
				}
			}
		}

		return nil
	})
	if errors.Is(err, adminwrite.ErrNoUsableAdministrator) {
		return 0, nil, ErrProtected
	}
	return id, members, err
}
