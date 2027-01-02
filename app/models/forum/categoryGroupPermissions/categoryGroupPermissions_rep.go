package categoryGroupPermissions

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
)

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
