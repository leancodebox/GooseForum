package accessadminservice

import (
	"errors"
	"strings"

	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/accesswrite"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"gorm.io/gorm"
)

var (
	ErrInvalidGroup          = errors.New("invalid access group")
	ErrSystemGroupImmutable  = errors.New("system access group is immutable")
	ErrInvalidMember         = accessGroupMembers.ErrInvalidMember
	ErrInvalidGrant          = errors.New("invalid category grant")
	ErrApplicationNotAllowed = errors.New("access group does not accept applications")
)

type CategoryRestrictionConflictError = accesswrite.CategoryRestrictionConflictError

type GroupInput struct {
	ID        uint64
	Name      string
	JoinMode  string
	Status    int8
	CreatedBy uint64
}

type GrantInput struct {
	AccessGroupID uint64 `json:"accessGroupId"`
	Level         int8   `json:"level"`
}

func SaveGroup(input GroupInput) (accessGroups.Entity, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 128 || !validJoinMode(input.JoinMode) || (input.Status != accessGroups.StatusEnabled && input.Status != accessGroups.StatusDisabled) {
		return accessGroups.Entity{}, ErrInvalidGroup
	}
	if input.ID == 0 {
		entity := accessGroups.Entity{Name: name, JoinMode: input.JoinMode, Status: input.Status, CreatedBy: input.CreatedBy}
		if err := accessGroups.Create(&entity); err != nil {
			return accessGroups.Entity{}, err
		}
		return entity, nil
	}
	entity, err := accessGroups.Get(input.ID)
	if err != nil || entity.Id == 0 {
		return accessGroups.Entity{}, ErrInvalidGroup
	}
	if entity.SystemKey != nil {
		return accessGroups.Entity{}, ErrSystemGroupImmutable
	}
	members, err := accessGroupMembers.ByGroupID(entity.Id)
	if err != nil {
		return accessGroups.Entity{}, err
	}
	entity.Name = name
	entity.JoinMode = input.JoinMode
	entity.Status = input.Status
	if err := accessGroups.Save(&entity); err != nil {
		return accessGroups.Entity{}, err
	}
	accesscontrol.InvalidateGroup(entity.Id)
	for _, member := range members {
		accesscontrol.InvalidateUser(member.UserId)
	}
	return entity, nil
}

func SaveCategoryWithDefaults(entity *category.Entity, create bool, kind *category.Type, autoCloseDays *int) error {
	if entity == nil {
		return errors.New("category is required")
	}
	invalidatedGroupIDs, err := accesswrite.SaveCategoryWithDefaults(entity, create, kind, autoCloseDays)
	if err != nil {
		return err
	}
	accesscontrol.InvalidateGroup(invalidatedGroupIDs...)
	return nil
}

func DeleteCategory(entity *category.Entity) error {
	if entity == nil || entity.Id == 0 {
		return errors.New("category is required")
	}
	grants, err := categoryGroupPermissions.ByCategoryIDs([]uint64{entity.Id})
	if err != nil {
		return err
	}
	err = accesswrite.DeleteCategory(entity)
	if err != nil {
		return err
	}
	ids := make([]uint64, 0, len(grants))
	for _, grant := range grants {
		ids = append(ids, grant.AccessGroupId)
	}
	accesscontrol.InvalidateGroup(ids...)
	return nil
}

func DeleteGroup(groupID uint64) error {
	group, err := accessGroups.Get(groupID)
	if err != nil || group.Id == 0 {
		return ErrInvalidGroup
	}
	if group.SystemKey != nil {
		return ErrSystemGroupImmutable
	}
	userIDs, err := accesswrite.DeleteGroup(&group)
	if err != nil {
		return err
	}
	for _, userID := range userIDs {
		accesscontrol.InvalidateUser(userID)
	}
	accesscontrol.InvalidateGroup(groupID)
	return nil
}

func SaveMember(groupID, userID uint64, role string, actorID uint64) (accessGroupMembers.Entity, error) {
	group, err := accessGroups.Get(groupID)
	if err != nil || group.Id == 0 || group.SystemKey != nil || group.Status != accessGroups.StatusEnabled || userID == 0 || (role != accessGroupMembers.MemberRoleMember && role != accessGroupMembers.MemberRoleManager) {
		return accessGroupMembers.Entity{}, ErrInvalidMember
	}
	entity, err := accessGroupMembers.Activate(groupID, userID, role, actorID)
	if err != nil {
		return accessGroupMembers.Entity{}, err
	}
	accesscontrol.InvalidateUser(userID)
	return entity, nil
}

func DeleteMember(groupID, memberID uint64) error {
	members, err := accessGroupMembers.ByGroupID(groupID)
	if err != nil {
		return err
	}
	for _, member := range members {
		if member.Id != memberID {
			continue
		}
		if err := accessGroupMembers.Delete(&member); err != nil {
			return err
		}
		accesscontrol.InvalidateUser(member.UserId)
		return nil
	}
	return ErrInvalidMember
}

func ApplyToGroup(groupID, userID uint64) error {
	group, err := accessGroups.Get(groupID)
	if err != nil || group.Id == 0 || group.SystemKey != nil || group.Status != accessGroups.StatusEnabled || group.JoinMode != accessGroups.JoinModeApplication || userID == 0 {
		return ErrApplicationNotAllowed
	}
	member, findErr := accessGroupMembers.GetByGroupUser(groupID, userID)
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return findErr
	}
	if member.Status == accessGroupMembers.StatusEnabled || member.Status == accessGroupMembers.StatusPending {
		return nil
	}
	member.AccessGroupId = groupID
	member.UserId = userID
	member.MemberRole = accessGroupMembers.MemberRoleMember
	member.Status = accessGroupMembers.StatusPending
	return accessGroupMembers.Save(&member)
}

func ReviewApplication(groupID, memberID uint64, approve bool) error {
	userID, err := accessGroupMembers.ReviewApplication(groupID, memberID, approve)
	if err == nil {
		accesscontrol.InvalidateUser(userID)
	}
	return err
}

// ReplaceCategoryGrants swaps a category's grants. A public category cannot be
// made restricted while it is still attached to multi-category topics: the
// single-restricted-category invariant must hold before visibility narrows.
func ReplaceCategoryGrants(categoryID uint64, grants []GrantInput) error {
	canonical, _, err := validateGrants(grants)
	if err != nil {
		return err
	}
	existing, err := categoryGroupPermissions.ByCategoryIDs([]uint64{categoryID})
	if err != nil {
		return err
	}

	err = accesswrite.ReplaceCategoryGrants(categoryID, canonical)
	if err != nil {
		return err
	}
	ids := make([]uint64, 0, len(canonical)+len(existing))
	for id := range canonical {
		ids = append(ids, id)
	}
	for _, grant := range existing {
		ids = append(ids, grant.AccessGroupId)
	}
	accesscontrol.InvalidateGroup(ids...)
	return nil
}

func validateGrants(grants []GrantInput) (map[uint64]int8, map[uint64]accessGroups.Entity, error) {
	all, err := accessGroups.All()
	if err != nil {
		return nil, nil, err
	}
	groups := make(map[uint64]accessGroups.Entity, len(all))
	for _, group := range all {
		if group.Status == accessGroups.StatusEnabled {
			groups[group.Id] = group
		}
	}
	canonical := make(map[uint64]int8, len(grants))
	for _, grant := range grants {
		if groups[grant.AccessGroupID].Id == 0 || grant.Level < 0 || grant.Level > categoryGroupPermissions.PermissionManage {
			return nil, nil, ErrInvalidGrant
		}
		canonical[grant.AccessGroupID] = grant.Level
	}
	return canonical, groups, nil
}

func validJoinMode(value string) bool {
	return value == accessGroups.JoinModeInviteOnly || value == accessGroups.JoinModeApplication
}
