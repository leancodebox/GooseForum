package moderationservice

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

const snapshotTTL = time.Minute

type Grant struct {
	UserID    uint64
	ScopeType string
	ScopeID   uint64
}

type Snapshot struct {
	Grants    []Grant
	byUser    map[uint64]moderators.Scope
	ExpiresAt time.Time
}

var (
	snapshotValue atomic.Value
	refreshMu     sync.Mutex
)

func IsAdmin(userID uint64) bool {
	if userID == 0 {
		return false
	}
	roleID, ok := userservice.GetUserRoleId(userID)
	return ok && permission.CheckRole(roleID, permission.Admin)
}

func CanAccessModeration(userID uint64) bool {
	return IsAdmin(userID) || IsModerator(userID)
}

func IsModerator(userID uint64) bool {
	if userID == 0 {
		return false
	}
	_, ok := snapshot().byUser[userID]
	return ok
}

func CanModerateAnyCategory(userID uint64, categoryIDs []uint64) bool {
	if IsAdmin(userID) {
		return true
	}
	if userID == 0 {
		return false
	}
	scope := snapshot().byUser[userID]
	if scope.Global {
		return true
	}
	for _, id := range categoryIDs {
		if slices.Contains(scope.CategoryIDs, id) {
			return true
		}
	}
	return false
}

func ScopeForUser(userID uint64) (bool, []uint64) {
	if IsAdmin(userID) {
		return true, nil
	}
	scope := snapshot().byUser[userID]
	return scope.Global, append([]uint64{}, scope.CategoryIDs...)
}

// FilterUserIDsForCategory evaluates a whole batch against one immutable
// moderation snapshot instead of scanning the snapshot once per user.
func FilterUserIDsForCategory(userIDs []uint64, categoryID uint64) []uint64 {
	if len(userIDs) == 0 || categoryID == 0 {
		return nil
	}
	byUser := snapshot().byUser
	seen := make(map[uint64]struct{})
	result := make([]uint64, 0, min(len(userIDs), len(byUser)))
	for _, userID := range userIDs {
		scope := byUser[userID]
		if !scope.Global && !slices.Contains(scope.CategoryIDs, categoryID) {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		seen[userID] = struct{}{}
		result = append(result, userID)
	}
	return result
}

func Invalidate() {
	// A refresh started before a revocation must not republish stale grants.
	refreshMu.Lock()
	defer refreshMu.Unlock()
	snapshotValue.Store(Snapshot{})
}

func snapshot() Snapshot {
	if value, ok := snapshotValue.Load().(Snapshot); ok && time.Now().Before(value.ExpiresAt) {
		return value
	}
	refreshMu.Lock()
	defer refreshMu.Unlock()
	if value, ok := snapshotValue.Load().(Snapshot); ok && time.Now().Before(value.ExpiresAt) {
		return value
	}
	next := loadSnapshot()
	snapshotValue.Store(next)
	return next
}

func loadSnapshot() Snapshot {
	rows := moderators.AllEnabled()
	grants := make([]Grant, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.UserId == 0 {
			continue
		}
		grants = append(grants, Grant{
			UserID:    row.UserId,
			ScopeType: row.ScopeType,
			ScopeID:   row.ScopeId,
		})
	}
	return newSnapshot(grants)
}

func newSnapshot(grants []Grant) Snapshot {
	byUser := make(map[uint64]moderators.Scope)
	for _, grant := range grants {
		scope := byUser[grant.UserID]
		switch grant.ScopeType {
		case moderators.ScopeGlobal:
			scope.Global = true
		case moderators.ScopeCategory:
			scope.CategoryIDs = append(scope.CategoryIDs, grant.ScopeID)
		}
		byUser[grant.UserID] = scope
	}
	return Snapshot{Grants: grants, byUser: byUser, ExpiresAt: time.Now().Add(snapshotTTL)}
}
