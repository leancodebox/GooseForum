package accesscontrol

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/batchread"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/bundles/trustlevel"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

const (
	MaxActiveCustomGroups = accessGroupMembers.MaxActiveCustomGroups
	metadataTTL           = 2 * time.Minute
)

var ErrTooManyActiveGroups = accessGroupMembers.ErrTooManyActiveGroups

var (
	ErrCategoryRequired         = topicCategoryIndex.ErrCategoryRequired
	ErrTooManyCategories        = topicCategoryIndex.ErrTooManyCategories
	ErrCategoryPermissionDenied = errors.New("category capability is insufficient")
	ErrRestrictedCategorySingle = categoryGroupPermissions.ErrRestrictedCategorySingle
)

type TopicCategoryWrite struct {
	Current    []uint64
	Next       []uint64
	Publishing bool
	NewTopic   bool
}

type Capability int8

const (
	CapabilityNone   Capability = 0
	CapabilityRead   Capability = Capability(categoryGroupPermissions.PermissionRead)
	CapabilityReply  Capability = Capability(categoryGroupPermissions.PermissionReply)
	CapabilityCreate Capability = Capability(categoryGroupPermissions.PermissionCreate)
	CapabilityManage Capability = Capability(categoryGroupPermissions.PermissionManage)
)

type CategoryGrant struct {
	CategoryID uint64
	Capability Capability
}

type Store interface {
	SystemGroupIDs() (map[string]uint64, error)
	ActiveCustomGroupIDs(userID uint64) ([]uint64, error)
	EnabledCategoryGrants(groupID uint64) ([]CategoryGrant, error)
}

type batchReadableStore interface {
	ActiveUserIDsWithCategoryCapability(userIDs []uint64, categoryID uint64, required Capability) ([]uint64, error)
}

type trustStore interface {
	TrustLevels(userIDs []uint64) ([]users.TrustIdentity, error)
}

type Snapshot struct {
	levels            map[uint64]Capability
	globalManage      bool
	listCacheAudience string
	listCacheable     bool
}

func (snapshot Snapshot) Capability(categoryID uint64) Capability {
	if snapshot.globalManage {
		return CapabilityManage
	}
	return snapshot.levels[categoryID]
}

func (snapshot Snapshot) CanReadCategory(categoryID uint64) bool {
	return snapshot.Capability(categoryID) >= CapabilityRead
}

func (snapshot Snapshot) CanReplyCategory(categoryID uint64) bool {
	return snapshot.Capability(categoryID) >= CapabilityReply
}

func (snapshot Snapshot) CanCreateCategory(categoryID uint64) bool {
	return snapshot.Capability(categoryID) >= CapabilityCreate
}

func (snapshot Snapshot) CanManageCategory(categoryID uint64) bool {
	return snapshot.Capability(categoryID) >= CapabilityManage
}

func (snapshot Snapshot) CanManageAnyCategory(categoryIDs []uint64) bool {
	if snapshot.globalManage {
		return true
	}
	return slices.ContainsFunc(categoryIDs, snapshot.CanManageCategory)
}

// MainCategoryOf returns the category a topic draws its visibility from: the
// first one selected. The rest are auxiliary tags and never widen or narrow
// who can read the topic.
func MainCategoryOf(categoryIDs []uint64) uint64 {
	for _, categoryID := range categoryIDs {
		if categoryID != 0 {
			return categoryID
		}
	}
	return 0
}

func ValidateCategorySelection(actor Snapshot, categoryIDs []uint64, required Capability) ([]uint64, error) {
	categoryIDs, err := topicCategoryIndex.CanonicalTopicCategoryIDs(categoryIDs)
	if err != nil {
		return nil, err
	}
	for _, categoryID := range categoryIDs {
		if actor.Capability(categoryID) < required {
			return nil, ErrCategoryPermissionDenied
		}
	}
	return categoryIDs, nil
}

func ValidateRestrictedCategorySelection(everyone Snapshot, categoryIDs []uint64) error {
	if len(categoryIDs) <= 1 {
		return nil
	}
	for _, categoryID := range categoryIDs {
		if !everyone.CanReadCategory(categoryID) {
			return ErrRestrictedCategorySingle
		}
	}
	return nil
}

// ValidateTopicCategoryWrite centralizes category authorization for topic
// creation, editing, publishing, and category changes. Only the main category
// decides who can read a topic, so only a change of main category changes
// visibility, and only that is escalated to a management operation.
func ValidateTopicCategoryWrite(actor Snapshot, everyone Snapshot, input TopicCategoryWrite) ([]uint64, error) {
	if input.NewTopic {
		next, err := ValidateCategorySelection(actor, input.Next, CapabilityCreate)
		if err != nil {
			return nil, err
		}
		if err := ValidateRestrictedCategorySelection(everyone, next); err != nil {
			return nil, err
		}
		return next, nil
	}
	current := uniqueNonZeroPreservingOrder(input.Current)
	currentMain := MainCategoryOf(current)
	if currentMain == 0 || !actor.CanReadCategory(currentMain) {
		return nil, ErrCategoryPermissionDenied
	}
	required := CapabilityRead
	changed := !SameCategorySelection(current, input.Next)
	if input.Publishing || changed {
		required = CapabilityCreate
	}
	next, err := ValidateCategorySelection(actor, input.Next, required)
	if err != nil {
		return nil, err
	}
	if err := ValidateRestrictedCategorySelection(everyone, next); err != nil {
		return nil, err
	}
	nextMain := MainCategoryOf(next)
	if currentMain != nextMain && (!everyone.CanReadCategory(currentMain) || !everyone.CanReadCategory(nextMain)) {
		if !actor.CanManageCategory(currentMain) || !actor.CanManageCategory(nextMain) {
			return nil, ErrCategoryPermissionDenied
		}
	}
	return next, nil
}

// SameCategorySelection compares order-sensitively: the first entry is the main
// category, so reordering the same three categories is a real change.
func SameCategorySelection(a []uint64, b []uint64) bool {
	return slices.Equal(uniqueNonZeroPreservingOrder(a), uniqueNonZeroPreservingOrder(b))
}

func (snapshot Snapshot) ReadableCategoryIDs() []uint64 {
	return snapshot.categoryIDsAtLeast(CapabilityRead)
}

func (snapshot Snapshot) CreatableCategoryIDs() []uint64 {
	return snapshot.categoryIDsAtLeast(CapabilityCreate)
}

func (snapshot Snapshot) ManageableCategoryIDs() []uint64 {
	return snapshot.categoryIDsAtLeast(CapabilityManage)
}

// ManageableCategories visits explicit grants without allocating or sorting an ID list.
func (snapshot Snapshot) ManageableCategories() iter.Seq[uint64] {
	return func(yield func(uint64) bool) {
		for id, level := range snapshot.levels {
			if id != 0 && level >= CapabilityManage && !yield(id) {
				return
			}
		}
	}
}

func (snapshot Snapshot) HasAnyManage() bool {
	if snapshot.globalManage {
		return true
	}
	for _, capability := range snapshot.levels {
		if capability >= CapabilityManage {
			return true
		}
	}
	return false
}

func (snapshot Snapshot) HasGlobalManage() bool {
	return snapshot.globalManage
}

func (snapshot Snapshot) ListCacheAudience() (string, bool) {
	return snapshot.listCacheAudience, snapshot.listCacheable && snapshot.listCacheAudience != ""
}

func (snapshot Snapshot) categoryIDsAtLeast(required Capability) []uint64 {
	categoryIDs := make([]uint64, 0, len(snapshot.levels))
	for categoryID, level := range snapshot.levels {
		if categoryID > 0 && level >= required {
			categoryIDs = append(categoryIDs, categoryID)
		}
	}
	slices.Sort(categoryIDs)
	return categoryIDs
}

type Resolver struct {
	store Store

	membershipCache sharedcache.Cache[[]uint64]
	grantCache      sharedcache.Cache[[]CategoryGrant]
	systemCache     sharedcache.Cache[map[string]uint64]

	globalContentManager func(userID uint64) bool
	moderationScope      func(userID uint64) (global bool, categoryIDs []uint64)
	batchContentManagers func(userIDs []uint64) []uint64
	batchModerators      func(userIDs []uint64, categoryID uint64) []uint64
}

// FilterReadableUserIDs filters a batch for a single category while preserving
// input order. The default resolver uses one membership query for the entire
// batch; custom resolvers fall back to Resolve so tests and integrations retain
// exactly the same semantics without implementing the optional batch store.
func (resolver *Resolver) FilterReadableUserIDs(userIDs []uint64, categoryID uint64) ([]uint64, error) {
	userIDs = uniqueNonZeroPreservingOrder(userIDs)
	if len(userIDs) == 0 || categoryID == 0 {
		return []uint64{}, nil
	}
	if resolver == nil || resolver.store == nil {
		return nil, errors.New("access control resolver is not configured")
	}
	batchStore, supportsBatch := resolver.store.(batchReadableStore)
	if !supportsBatch {
		return resolver.filterReadableUserIDsIndividually(userIDs, categoryID)
	}

	systemGroupIDs, live, err := resolver.loadSystemGroups()
	if err != nil {
		return nil, err
	}
	for _, systemKey := range []string{accessGroups.SystemKeyEveryone, accessGroups.SystemKeyRegistered} {
		groupID := systemGroupIDs[systemKey]
		if groupID == 0 {
			return nil, errors.New("required system access groups are missing")
		}
		grants, err := resolver.loadGroupGrants(groupID, live)
		if err != nil {
			return nil, err
		}
		for _, grant := range grants {
			if grant.CategoryID == categoryID && grant.Capability >= CapabilityRead {
				return userIDs, nil
			}
		}
	}

	readableUserIDs, err := batchStore.ActiveUserIDsWithCategoryCapability(userIDs, categoryID, CapabilityRead)
	if err != nil {
		return nil, fmt.Errorf("filter access group members: %w", err)
	}
	readable := make(map[uint64]struct{}, len(readableUserIDs))
	for _, userID := range readableUserIDs {
		readable[userID] = struct{}{}
	}
	if store, ok := resolver.store.(trustStore); ok {
		identities, err := store.TrustLevels(userIDs)
		if err != nil {
			return nil, err
		}
		for _, d := range trustlevel.Definitions() {
			if d.SystemKey == "" || systemGroupIDs[d.SystemKey] == 0 {
				continue
			}
			grants, err := resolver.loadGroupGrants(systemGroupIDs[d.SystemKey], live)
			if err != nil {
				return nil, err
			}
			for _, g := range grants {
				if g.CategoryID == categoryID && g.Capability >= CapabilityRead {
					for _, u := range identities {
						if trustlevel.Valid(u.TrustLevel) && u.TrustLevel >= d.Level {
							readable[u.Id] = struct{}{}
						}
					}
				}
			}
		}
	}
	if resolver.batchContentManagers != nil {
		for _, userID := range resolver.batchContentManagers(userIDs) {
			readable[userID] = struct{}{}
		}
	}
	if resolver.batchModerators != nil {
		for _, userID := range resolver.batchModerators(userIDs, categoryID) {
			readable[userID] = struct{}{}
		}
	}
	if resolver.batchContentManagers == nil || resolver.batchModerators == nil {
		for _, userID := range userIDs {
			if _, ok := readable[userID]; ok {
				continue
			}
			if resolver.batchContentManagers == nil && resolver.globalContentManager != nil && resolver.globalContentManager(userID) {
				readable[userID] = struct{}{}
				continue
			}
			if resolver.batchModerators == nil && resolver.moderationScope != nil {
				global, categoryIDs := resolver.moderationScope(userID)
				if global || slices.Contains(categoryIDs, categoryID) {
					readable[userID] = struct{}{}
				}
			}
		}
	}

	result := make([]uint64, 0, len(readable))
	for _, userID := range userIDs {
		if _, ok := readable[userID]; ok {
			result = append(result, userID)
		}
	}
	return result, nil
}

func (resolver *Resolver) filterReadableUserIDsIndividually(userIDs []uint64, categoryID uint64) ([]uint64, error) {
	result := make([]uint64, 0, len(userIDs))
	for _, userID := range userIDs {
		snapshot, err := resolver.Resolve(userID)
		if err != nil {
			return nil, err
		}
		if snapshot.CanReadCategory(categoryID) {
			result = append(result, userID)
		}
	}
	return result, nil
}

// Only the process owning all writers can rely on local invalidation.
func (resolver *Resolver) live() bool {
	_, production := resolver.store.(modelStore)
	return production && !sharedcache.SingleInstance()
}

func (resolver *Resolver) loadSystemGroups() (map[string]uint64, map[uint64][]CategoryGrant, error) {
	if resolver.live() {
		groups, err := systemGroups.GetMany(context.Background(), systemKeys)
		if err != nil {
			return nil, nil, err
		}
		ids := make(map[string]uint64, len(groups))
		grants := make(map[uint64][]CategoryGrant, len(groups))
		for key, g := range groups {
			ids[key] = g.id
			grants[g.id] = g.grants
		}
		return ids, grants, nil
	}
	groupIDs, err := resolver.systemCache.GetOrLoad(context.Background(), "system", metadataTTL, func(context.Context) (map[string]uint64, error) { return resolver.store.SystemGroupIDs() })
	if err != nil {
		return nil, nil, fmt.Errorf("load system access groups: %w", err)
	}
	return groupIDs, nil, nil
}

func (resolver *Resolver) loadGroupGrants(groupID uint64, live map[uint64][]CategoryGrant) ([]CategoryGrant, error) {
	if live != nil {
		return live[groupID], nil
	}
	grants, err := resolver.grantCache.GetOrLoad(context.Background(), strconv.FormatUint(groupID, 10), metadataTTL, func(context.Context) ([]CategoryGrant, error) { return resolver.store.EnabledCategoryGrants(groupID) })
	if err != nil {
		return nil, fmt.Errorf("load category grants for group %d: %w", groupID, err)
	}
	return grants, nil
}

func NewResolver(
	store Store,
	globalContentManager func(userID uint64) bool,
	moderationScope func(userID uint64) (bool, []uint64),
) *Resolver {
	return &Resolver{
		store:                store,
		membershipCache:      sharedcache.NewLocal[[]uint64]("access-group-members", cacheconfig.Current().AccessGroupMembers),
		grantCache:           sharedcache.NewLocal[[]CategoryGrant]("access-group-grants", cacheconfig.Current().AccessGroupGrants),
		systemCache:          sharedcache.NewLocal[map[string]uint64]("access-system-groups", 1),
		globalContentManager: globalContentManager,
		moderationScope:      moderationScope,
	}
}

// UserContext is scoped to one authenticated request. Never retain it across a wait.
type UserContext struct {
	ID      uint64
	Account users.AccountState
}

func (u UserContext) Resolve() (Snapshot, error) {
	return Default.resolveUser(u)
}

func (resolver *Resolver) Resolve(userID uint64) (Snapshot, error) {
	return resolver.resolveUser(UserContext{ID: userID})
}

func (resolver *Resolver) resolveUser(u UserContext) (Snapshot, error) {
	userID := u.ID
	snapshot, err := resolver.resolveBase(u)
	if err == nil && userID != 0 && !snapshot.globalManage && resolver.moderationScope != nil {
		snapshot.applyModeratorScope(resolver.moderationScope(userID))
	}
	return snapshot, err
}

// ResolveForSiteStatus rechecks grants at delivery, including in single-instance mode.
func ResolveForSiteStatus(ctx context.Context, userID uint64) (Snapshot, error) {
	return (UserContext{ID: userID}).ResolveForSiteStatus(ctx)
}

func (u UserContext) ResolveForSiteStatus(ctx context.Context) (Snapshot, error) {
	userID := u.ID
	snapshot, err := Default.resolveBase(u)
	if err != nil || userID == 0 || snapshot.globalManage {
		return snapshot, err
	}
	scope, err := moderationservice.FreshScope(ctx, userID)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.applyModeratorScope(scope.Global, scope.CategoryIDs)
	return snapshot, nil
}

func (resolver *Resolver) resolveBase(u UserContext) (Snapshot, error) {
	userID := u.ID
	if resolver == nil || resolver.store == nil {
		return Snapshot{}, errors.New("access control resolver is not configured")
	}
	systemGroupIDs, live, err := resolver.loadSystemGroups()
	if err != nil {
		return Snapshot{}, err
	}
	everyoneID := systemGroupIDs[accessGroups.SystemKeyEveryone]
	registeredID := systemGroupIDs[accessGroups.SystemKeyRegistered]
	if everyoneID == 0 || registeredID == 0 {
		return Snapshot{}, errors.New("required system access groups are missing")
	}

	groupIDs := []uint64{everyoneID}
	listCacheAudience := "guest"
	listCacheable := true
	if userID != 0 {
		listCacheAudience = "registered"
		groupIDs = append(groupIDs, registeredID)
		if store, ok := resolver.store.(trustStore); ok {
			level := u.Account.TrustLevel
			if u.Account.Id != userID {
				identities, err := store.TrustLevels([]uint64{userID})
				if err != nil {
					return Snapshot{}, err
				}
				if len(identities) != 1 || identities[0].Id != userID {
					return Snapshot{}, errors.New("invalid user trust identity")
				}
				level = identities[0].TrustLevel
			}
			if !trustlevel.Valid(level) {
				return Snapshot{}, errors.New("invalid user trust level")
			}
			listCacheAudience = fmt.Sprintf("registered:trust:%d", level)
			for _, d := range trustlevel.Definitions() {
				if d.SystemKey != "" && level >= d.Level && systemGroupIDs[d.SystemKey] > 0 {
					groupIDs = append(groupIDs, systemGroupIDs[d.SystemKey])
				}
			}
		}
		var customGroupIDs []uint64
		if live != nil {
			customGroupIDs, err = resolver.store.ActiveCustomGroupIDs(userID)
		} else {
			customGroupIDs, err = resolver.membershipCache.GetOrLoad(context.Background(), strconv.FormatUint(userID, 10), metadataTTL, func(context.Context) ([]uint64, error) { return resolver.store.ActiveCustomGroupIDs(userID) })
		}
		if err != nil {
			return Snapshot{}, fmt.Errorf("load access group memberships: %w", err)
		}
		customGroupIDs = uniqueNonZero(customGroupIDs)
		if len(customGroupIDs) > MaxActiveCustomGroups {
			return Snapshot{}, fmt.Errorf("%w: user %d has %d", ErrTooManyActiveGroups, userID, len(customGroupIDs))
		}
		if len(customGroupIDs) > 0 {
			listCacheable = false
			if live != nil {
				rows, err := liveGrants.GetMany(context.Background(), customGroupIDs)
				if err != nil {
					return Snapshot{}, err
				}
				for id, grants := range rows {
					live[id] = grants
				}
			}
			groupIDs = append(groupIDs, customGroupIDs...)
		}
	}
	levels := make(map[uint64]Capability)
	for _, groupID := range uniqueNonZero(groupIDs) {
		grants, err := resolver.loadGroupGrants(groupID, live)
		if err != nil {
			return Snapshot{}, err
		}
		mergeGrants(levels, grants)
	}

	snapshot := Snapshot{
		levels:            levels,
		listCacheAudience: listCacheAudience,
		listCacheable:     listCacheable,
	}
	if userID != 0 && resolver.isGlobalManager(u) {
		snapshot.globalManage = true
		snapshot.listCacheable = false
	}
	return snapshot, nil
}

func (snapshot *Snapshot) applyModeratorScope(global bool, categoryIDs []uint64) {
	if global {
		snapshot.globalManage = true
		snapshot.listCacheable = false
		return
	}
	for _, categoryID := range categoryIDs {
		if categoryID > 0 {
			snapshot.levels[categoryID] = CapabilityManage
			snapshot.listCacheable = false
		}
	}
}

func (resolver *Resolver) InvalidateUser(userID uint64) {
	if resolver != nil && userID != 0 && !resolver.live() {
		resolver.membershipCache.Delete(context.Background(), strconv.FormatUint(userID, 10))
	}
}

func (resolver *Resolver) InvalidateGroup(groupID uint64) {
	if resolver != nil && groupID != 0 && !resolver.live() {
		resolver.grantCache.Delete(context.Background(), strconv.FormatUint(groupID, 10))
	}
}

func (resolver *Resolver) InvalidateSystemGroups() {
	if resolver != nil && !resolver.live() {
		resolver.systemCache.Clear(context.Background())
	}
}

func mergeGrants(levels map[uint64]Capability, grants []CategoryGrant) {
	for _, grant := range grants {
		if grant.CategoryID == 0 || grant.Capability < CapabilityRead || grant.Capability > CapabilityManage {
			continue
		}
		if levels[grant.CategoryID] < grant.Capability {
			levels[grant.CategoryID] = grant.Capability
		}
	}
}

func uniqueNonZero(values []uint64) []uint64 {
	result := uniqueNonZeroPreservingOrder(values)
	slices.Sort(result)
	return result
}

func uniqueNonZeroPreservingOrder(values []uint64) []uint64 {
	result := make([]uint64, 0, len(values))
	seen := make(map[uint64]struct{}, len(values))
	for _, value := range values {
		if value == 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

type modelStore struct{}

func (modelStore) TrustLevels(userIDs []uint64) ([]users.TrustIdentity, error) {
	return users.TrustIdentities(userIDs)
}

var systemKeys = append([]string{accessGroups.SystemKeyEveryone, accessGroups.SystemKeyRegistered}, trustlevel.SystemKeys()...)

type systemGroup struct {
	id     uint64
	grants []CategoryGrant
}

var systemGroups = batchread.New(func(ctx context.Context, keys []string) (map[string]systemGroup, error) {
	rows, err := categoryGroupPermissions.SystemGrants(ctx, keys)
	if err != nil {
		return nil, err
	}
	result := make(map[string]systemGroup, len(keys))
	for _, row := range rows {
		g := result[row.SystemKey]
		g.id = row.AccessGroupId
		if row.CategoryId != 0 {
			g.grants = append(g.grants, CategoryGrant{CategoryID: row.CategoryId, Capability: Capability(row.PermissionLevel)})
		}
		result[row.SystemKey] = g
	}
	return result, nil
})

func (modelStore) SystemGroupIDs() (map[string]uint64, error) {
	groups, err := accessGroups.GetBySystemKeys(systemKeys)
	if err != nil {
		return nil, err
	}
	result := make(map[string]uint64, len(groups))
	for _, group := range groups {
		if group.SystemKey != nil {
			result[*group.SystemKey] = group.Id
		}
	}
	return result, nil
}

var liveGrants = batchread.New(readGrants)

func readGrants(ctx context.Context, ids []uint64) (map[uint64][]CategoryGrant, error) {
	rows, err := categoryGroupPermissions.EnabledByGroups(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[uint64][]CategoryGrant, len(ids))
	for _, row := range rows {
		result[row.AccessGroupId] = append(result[row.AccessGroupId], CategoryGrant{CategoryID: row.CategoryId, Capability: Capability(row.PermissionLevel)})
	}
	return result, nil
}

var customGroups = batchread.New(accessGroupMembers.ActiveGroupIDsByUsers)

func (modelStore) ActiveCustomGroupIDs(userID uint64) ([]uint64, error) {
	return customGroups.Get(context.Background(), userID)
}

func (modelStore) EnabledCategoryGrants(groupID uint64) ([]CategoryGrant, error) {
	rows, err := readGrants(context.Background(), []uint64{groupID})
	return rows[groupID], err
}

func (modelStore) ActiveUserIDsWithCategoryCapability(userIDs []uint64, categoryID uint64, required Capability) ([]uint64, error) {
	return accessGroupMembers.ActiveUserIDsWithCategoryCapability(userIDs, categoryID, int8(required))
}

func (resolver *Resolver) isGlobalManager(u UserContext) bool {
	if u.Account.Id == u.ID {
		return canManageContent(u.Account.RoleId)
	}
	return resolver.globalContentManager != nil && resolver.globalContentManager(u.ID)
}

func defaultGlobalContentManager(userID uint64) bool {
	roleID, ok := userservice.GetUserRoleId(userID)
	return ok && canManageContent(roleID)
}

func canManageContent(roleID uint64) bool {
	return permission.CheckRole(roleID, permission.TopicsManager)
}

func defaultBatchContentManagers(userIDs []uint64) []uint64 {
	userMap := users.GetMapByIds(userIDs)
	roleIDs := make([]uint64, 0, len(userMap))
	for _, user := range userMap {
		if user != nil && user.RoleId > 0 {
			roleIDs = append(roleIDs, user.RoleId)
		}
	}
	roleIDs = uniqueNonZero(roleIDs)
	if len(roleIDs) == 0 {
		return nil
	}
	permissionsByRole := rolePermissionRs.GetRsGroupByRoleIds(roleIDs)
	result := make([]uint64, 0)
	for _, userID := range userIDs {
		user := userMap[userID]
		if user == nil {
			continue
		}
		permissions := permissionsByRole[user.RoleId]
		if slices.Contains(permissions, permission.Admin.Id()) || slices.Contains(permissions, permission.TopicsManager.Id()) {
			result = append(result, userID)
		}
	}
	return result
}

func newDefaultResolver() *Resolver {
	return &Resolver{
		store:                modelStore{},
		membershipCache:      sharedcache.NewFenced[[]uint64]("access-group-members", cacheconfig.Current().AccessGroupMembers),
		grantCache:           sharedcache.NewFenced[[]CategoryGrant]("access-group-grants", cacheconfig.Current().AccessGroupGrants),
		systemCache:          sharedcache.NewFenced[map[string]uint64]("access-system-groups", 1),
		globalContentManager: defaultGlobalContentManager,
		moderationScope:      moderationservice.ModeratorScope,
		batchContentManagers: defaultBatchContentManagers,
		batchModerators:      moderationservice.FilterUserIDsForCategory,
	}
}

var Default = newDefaultResolver()

func Resolve(userID uint64) (Snapshot, error) {
	return Default.Resolve(userID)
}

func CanUserManageAnyCategory(userID uint64, categoryIDs []uint64) bool {
	snapshot, err := Resolve(userID)
	return err == nil && snapshot.CanManageAnyCategory(categoryIDs)
}

func ManagementScope(userID uint64) (global bool, categoryIDs []uint64, err error) {
	snapshot, err := Resolve(userID)
	if err != nil {
		return false, nil, err
	}
	return snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs(), nil
}

func FilterReadableUserIDs(userIDs []uint64, categoryID uint64) ([]uint64, error) {
	return Default.FilterReadableUserIDs(userIDs, categoryID)
}

func InvalidateUser(userID uint64) {
	Default.InvalidateUser(userID)
}

func InvalidateGroup(groupIDs ...uint64) {
	if len(groupIDs) == 0 {
		return
	}
	for _, id := range uniqueNonZero(groupIDs) {
		Default.InvalidateGroup(id)
	}
	hotdataserve.ClearTopicListCache()
}

func InvalidateSystemGroups() {
	Default.InvalidateSystemGroups()
	hotdataserve.ClearTopicListCache()
}
