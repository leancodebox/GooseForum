package accessGroupMembers

import (
	"context"
	"slices"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"gorm.io/gorm"
)

const categoryGrantStatusEnabled int8 = 1

type GroupGrant struct {
	SystemKey                 string
	AccessGroupId, CategoryId uint64
	PermissionLevel           int8
}

// ViewerGrants reads group membership and grants from the same statement.
// Keep groups without grants (including required system groups), and fetch
// one extra membership so the caller can reject accounts over the limit.
func ViewerGrants(ctx context.Context, keys []string, userID uint64) ([]GroupGrant, error) {
	groups := builder().Table("access_groups").Select("id, system_key").Where("system_key IN ? AND status = ?", keys, accessGroups.StatusEnabled)
	q := builder().WithContext(ctx).Table("(?) AS g", groups)
	if userID != 0 {
		// Start with this user's indexed memberships, even when the site
		// has many custom groups and the viewer belongs to none.
		custom := builder().Table("access_group_members AS m").Select("m.access_group_id AS id, NULL AS system_key").
			Where("m.user_id = ? AND m.status = ?", userID, StatusEnabled).
			Where("EXISTS (SELECT 1 FROM access_groups a WHERE a.id = m.access_group_id AND a.status = ? AND a.system_key IS NULL)", accessGroups.StatusEnabled).
			Limit(MaxActiveCustomGroups + 1)
		q = builder().WithContext(ctx).Table("(? UNION ALL SELECT * FROM (?) AS custom_groups) AS g", groups, custom)
	}
	var rows []GroupGrant
	err := q.Select("g.system_key, g.id AS access_group_id, p.category_id, p.permission_level").
		Joins("LEFT JOIN category_group_permissions AS p ON p.access_group_id = g.id AND p.status = ?", categoryGrantStatusEnabled).Find(&rows).Error
	return rows, err
}

func ActiveGroupIDsByUser(userID uint64) ([]uint64, error) {
	if userID == 0 {
		return []uint64{}, nil
	}
	groups, err := ActiveGroupIDsByUsers(context.Background(), []uint64{userID})
	slices.Sort(groups[userID])
	return groups[userID], err
}

func ActiveGroupIDsByUsers(ctx context.Context, userIDs []uint64) (map[uint64][]uint64, error) {
	var rows []struct{ UserId, AccessGroupId uint64 }
	err := builder().WithContext(ctx).
		Select("access_group_members.user_id, access_group_members.access_group_id").
		Joins("JOIN access_groups ON access_groups.id = access_group_members.access_group_id AND access_groups.status = ? AND access_groups.system_key IS NULL", accessGroups.StatusEnabled).
		Where(queryopt.In("access_group_members.user_id", userIDs)).
		Where(queryopt.Eq("access_group_members.status", StatusEnabled)).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	groups := make(map[uint64][]uint64)
	for _, row := range rows {
		groups[row.UserId] = append(groups[row.UserId], row.AccessGroupId)
	}
	return groups, nil
}

// ActiveUserIDsWithCategoryCapability filters a notification/audience batch in
// one query. System groups are handled by accesscontrol before this call; this
// query only considers enabled custom-group memberships and enabled grants.
func ActiveUserIDsWithCategoryCapability(userIDs []uint64, categoryID uint64, minimumLevel int8) ([]uint64, error) {
	if len(userIDs) == 0 || categoryID == 0 {
		return []uint64{}, nil
	}
	var readableUserIDs []uint64
	err := builder().
		Distinct("access_group_members.user_id").
		Joins("JOIN access_groups ON access_groups.id = access_group_members.access_group_id AND access_groups.status = ? AND access_groups.system_key IS NULL", accessGroups.StatusEnabled).
		Joins("JOIN category_group_permissions ON category_group_permissions.access_group_id = access_group_members.access_group_id AND category_group_permissions.status = ?", categoryGrantStatusEnabled).
		Where(queryopt.In("access_group_members.user_id", userIDs)).
		Where(queryopt.Eq("access_group_members.status", StatusEnabled)).
		Where(queryopt.Eq("category_group_permissions.category_id", categoryID)).
		Where("category_group_permissions.permission_level >= ?", minimumLevel).
		Order(queryopt.Asc("access_group_members.user_id")).
		Pluck("access_group_members.user_id", &readableUserIDs).Error
	return readableUserIDs, err
}

func ManagedGroupIDsByUser(userID uint64) ([]uint64, error) {
	if userID == 0 {
		return []uint64{}, nil
	}
	var groupIDs []uint64
	err := builder().
		Joins("JOIN access_groups ON access_groups.id = access_group_members.access_group_id AND access_groups.status = ? AND access_groups.system_key IS NULL", accessGroups.StatusEnabled).
		Where(queryopt.Eq("access_group_members.user_id", userID)).
		Where(queryopt.Eq("access_group_members.member_role", MemberRoleManager)).
		Where(queryopt.Eq("access_group_members.status", StatusEnabled)).
		Order(queryopt.Asc("access_group_members.access_group_id")).
		Pluck("access_group_members.access_group_id", &groupIDs).Error
	return groupIDs, err
}

func CountActiveCustomGroupsByUser(userID uint64) (int64, error) {
	return CountActiveCustomGroupsByUserWithDB(builder(), userID)
}

func CountActiveCustomGroupsByUserWithDB(db *gorm.DB, userID uint64) (int64, error) {
	if userID == 0 {
		return 0, nil
	}
	var count int64
	err := db.Model(&Entity{}).
		Joins("JOIN access_groups ON access_groups.id = access_group_members.access_group_id AND access_groups.status = ? AND access_groups.system_key IS NULL", accessGroups.StatusEnabled).
		Where(queryopt.Eq("access_group_members.user_id", userID)).
		Where(queryopt.Eq("access_group_members.status", StatusEnabled)).
		Count(&count).Error
	return count, err
}

func ByGroupID(groupID uint64) ([]Entity, error) {
	var entities []Entity
	err := builder().Where(queryopt.Eq("access_group_id", groupID)).Order(queryopt.Asc("id")).Find(&entities).Error
	return entities, err
}

func ByGroupIDs(groupIDs []uint64) ([]Entity, error) {
	if len(groupIDs) == 0 {
		return []Entity{}, nil
	}
	var entities []Entity
	err := builder().Where(queryopt.In("access_group_id", groupIDs)).Order(queryopt.Asc("access_group_id")).Order(queryopt.Asc("id")).Find(&entities).Error
	return entities, err
}

func ByGroupIDsAndUser(groupIDs []uint64, userID uint64) ([]Entity, error) {
	if len(groupIDs) == 0 || userID == 0 {
		return []Entity{}, nil
	}
	var entities []Entity
	err := builder().Where(queryopt.In("access_group_id", groupIDs)).Where(queryopt.Eq("user_id", userID)).Find(&entities).Error
	return entities, err
}

func All() ([]Entity, error) {
	var entities []Entity
	err := builder().Order(queryopt.Asc("access_group_id")).Order(queryopt.Asc("id")).Find(&entities).Error
	return entities, err
}

func GetByGroupUser(groupID, userID uint64) (Entity, error) {
	var entity Entity
	err := builder().Where(queryopt.Eq("access_group_id", groupID)).Where(queryopt.Eq("user_id", userID)).First(&entity).Error
	return entity, err
}

func Save(entity *Entity) error {
	return builder().Save(entity).Error
}

func Delete(entity *Entity) error {
	return builder().Delete(entity).Error
}
