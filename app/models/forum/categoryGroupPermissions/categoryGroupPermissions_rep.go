package categoryGroupPermissions

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
)

type SystemGrant struct {
	SystemKey                 string
	AccessGroupId, CategoryId uint64
	PermissionLevel           int8
}

// Preserve enabled system groups even when their last grant is revoked.
func SystemGrants(ctx context.Context, keys []string) ([]SystemGrant, error) {
	var rows []SystemGrant
	err := builder().WithContext(ctx).Table("access_groups AS g").
		Select("g.system_key, g.id AS access_group_id, p.category_id, p.permission_level").
		Joins("LEFT JOIN category_group_permissions AS p ON p.access_group_id = g.id AND p.status = ?", StatusEnabled).
		Where("g.system_key IN ? AND g.status = ?", keys, accessGroups.StatusEnabled).
		Find(&rows).Error
	return rows, err
}

func EnabledByGroups(ctx context.Context, ids []uint64) ([]Entity, error) {
	var entities []Entity
	err := builder().WithContext(ctx).
		Select("access_group_id", "category_id", "permission_level").
		Where(queryopt.In("access_group_id", ids)).
		Where(queryopt.Eq("status", StatusEnabled)).
		Find(&entities).Error
	return entities, err
}

func ByCategoryIDs(categoryIDs []uint64) ([]Entity, error) {
	if len(categoryIDs) == 0 {
		return []Entity{}, nil
	}
	var entities []Entity
	err := builder().Where(queryopt.In("category_id", categoryIDs)).Order(queryopt.Asc("category_id")).Order(queryopt.Asc("access_group_id")).Find(&entities).Error
	return entities, err
}

func Save(entity *Entity) error {
	return builder().Save(entity).Error
}
