package accountrestrictionservice

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/service/usersearchservice"

	"github.com/leancodebox/GooseForum/app/models/forum/accountrestrictions"
	"github.com/leancodebox/GooseForum/app/models/forum/adminwrite"
	"github.com/leancodebox/GooseForum/app/models/forum/oidcProviderStore"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

var (
	ErrInvalid   = errors.New("invalid account restriction")
	ErrProtected = errors.New("protected administrator account")
)

type Change struct {
	UserId   uint64     `json:"userId"`
	Status   string     `json:"restrictionStatus"`
	Until    *time.Time `json:"restrictionUntil"`
	Reason   string     `json:"restrictionReason"`
	RoleId   uint64     `json:"roleId"`
	Validate int8       `json:"validate"`
}

func Edit(actorID uint64, change Change) error {
	err := edit(actorID, change, time.Now())
	if user, err := users.Get(change.UserId); err == nil {
		userservice.RefreshUserCaches(&user)
	}
	return err
}

func edit(actorID uint64, change Change, now time.Time) error {
	change.Reason = strings.TrimSpace(change.Reason)
	if change.Status != users.RestrictionNormal && change.Status != users.RestrictionSuspended && change.Status != users.RestrictionBanned {
		return ErrInvalid
	}
	if change.Validate != 0 && change.Validate != 1 {
		return ErrInvalid
	}
	if utf8.RuneCountInString(change.Reason) > 500 {
		return ErrInvalid
	}
	if change.Status == users.RestrictionNormal {
		change.Until = nil
	}
	if change.Until != nil && !change.Until.After(now) {
		return ErrInvalid
	}
	var changed bool
	err := adminwrite.ChangeAccount(actorID, change.UserId, change.RoleId, permission.Admin.Id(), now, func(p adminwrite.Policy, target users.RestrictionAccount) (users.RestrictionUpdate, error) {
		actor, permissions := p.Actor, p.Permissions
		actorAdmin := actorID == 0 || permissions[actor.RoleId][permission.Admin.Id()]
		if actor.EffectiveRestriction(now) != users.RestrictionNormal || !actorAdmin && !permissions[actor.RoleId][permission.UserManager.Id()] {
			return users.RestrictionUpdate{}, ErrProtected
		}
		if !actorAdmin {
			for _, granted := range []map[uint64]bool{permissions[target.RoleId], permissions[change.RoleId]} {
				for permissionID := range granted {
					if !permissions[actor.RoleId][permissionID] {
						return users.RestrictionUpdate{}, ErrProtected
					}
				}
			}
		}
		if actorID == change.UserId && (change.Status != users.RestrictionNormal || change.RoleId != target.RoleId) {
			return users.RestrictionUpdate{}, ErrProtected
		}

		if change.RoleId != 0 && !p.RoleEffective {
			return users.RestrictionUpdate{}, ErrInvalid
		}
		oldStatus := target.RestrictionStatus
		if oldStatus == "" {
			oldStatus = target.EffectiveRestriction(now)
		}
		changed = oldStatus != change.Status || !sameTime(target.RestrictionUntil, change.Until) || target.RestrictionReason != change.Reason
		if changed && change.Reason == "" {
			return users.RestrictionUpdate{}, ErrInvalid
		}
		return users.RestrictionUpdate{RoleId: change.RoleId, Activation: change.Validate, Status: change.Status, Until: change.Until, Reason: change.Reason, RevokeSessions: changed && change.Status == users.RestrictionBanned || target.RoleId != change.RoleId}, nil
	})
	if errors.Is(err, adminwrite.ErrNoUsableAdministrator) {
		return ErrProtected
	}
	if err != nil {
		return err
	}
	if changed {
		defer usersearchservice.Sync(change.UserId)
	}
	if change.Status == users.RestrictionBanned {
		subject := strconv.FormatUint(change.UserId, 10)
		if err := oidcProviderStore.RevokeAccountTokens(subject, now); err != nil {
			return err
		}
	}
	if changed || change.Reason != "" {
		if err := accountrestrictions.EnsureHistory(&accountrestrictions.History{UserId: change.UserId, ActorId: actorID, Status: change.Status, Until: change.Until, Reason: change.Reason, CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}
