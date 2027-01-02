package moderationservice

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

var pageModerators = sharedcache.NewFenced[bool]("page-moderator", cacheconfig.Current().AccessGroupMembers)

var localScopes = sharedcache.NewLocal[map[uint64]moderators.Scope]("moderator-scopes", 1)

func FreshScope(ctx context.Context, id uint64) (moderators.Scope, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := moderators.EnabledScopes(ctx, []uint64{id})
	return rows[id], err
}

// Only a single process can invalidate a local grant index synchronously.
// Cluster reads never depend on delivery of a revocation message.
func scopes(ids []uint64) map[uint64]moderators.Scope {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var rows map[uint64]moderators.Scope
	var err error
	if sharedcache.SingleInstance() {
		rows, err = localScopes.GetOrLoad(ctx, "enabled", time.Minute, moderators.AllEnabledScopes)
	} else {
		rows, err = moderators.EnabledScopes(ctx, ids)
	}
	if err != nil {
		slog.Error("load moderator scopes", "err", err)
		return nil
	}
	return rows
}

func scopeFor(id uint64) moderators.Scope {
	if id == 0 {
		return moderators.Scope{}
	}
	return scopes([]uint64{id})[id]
}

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
	scope := scopeFor(userID)
	return scope.Global || len(scope.CategoryIDs) > 0
}

func CanModerateAnyCategory(userID uint64, categoryIDs []uint64) bool {
	if IsAdmin(userID) {
		return true
	}
	scope := scopeFor(userID)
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
	return ModeratorScope(userID)
}

// ModeratorScope is used when the caller has already evaluated role grants.
func ModeratorScope(userID uint64) (bool, []uint64) {
	scope := scopeFor(userID)
	return scope.Global, slices.Clone(scope.CategoryIDs)
}

// FilterUserIDsForCategory evaluates a whole batch against one immutable
// moderation snapshot instead of scanning the snapshot once per user.
func FilterUserIDsForCategory(userIDs []uint64, categoryID uint64) []uint64 {
	if len(userIDs) == 0 || categoryID == 0 {
		return nil
	}
	byUser := scopes(userIDs)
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

// A cached negative cannot confer a privilege. Positive results still
// require a current scope before revealing moderated content.
func PageScope(id uint64) (bool, []uint64) {
	var scope moderators.Scope
	loaded := false
	hasScope, err := pageModerators.GetOrLoad(context.Background(), strconv.FormatUint(id, 10), time.Minute, func(ctx context.Context) (bool, error) {
		var err error
		scope, err = FreshScope(ctx, id)
		loaded = true
		return scope.Global || len(scope.CategoryIDs) > 0, err
	})
	if err != nil || !hasScope {
		return false, nil
	}
	if !loaded {
		scope, err = FreshScope(context.Background(), id)
		if err != nil {
			return false, nil
		}
	}
	return scope.Global, scope.CategoryIDs
}

func Invalidate() {
	_ = pageModerators.Clear(context.Background())
	_ = localScopes.Clear(context.Background())
}
