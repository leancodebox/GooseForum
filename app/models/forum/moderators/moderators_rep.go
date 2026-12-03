package moderators

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
)

func Save(entity *Entity) error {
	return builder().Save(entity).Error
}

func Get(id uint64) (entity Entity) {
	if id == 0 {
		return entity
	}
	builder().First(&entity, id)
	return
}

func GetByUserScope(userId uint64, scopeType string, scopeId uint64) (entity Entity) {
	if userId == 0 || scopeType == "" {
		return entity
	}
	builder().
		Where(queryopt.Eq(fieldUserId, userId)).
		Where(queryopt.Eq(fieldScopeType, scopeType)).
		Where(queryopt.Eq(fieldScopeId, scopeId)).
		First(&entity)
	return
}

func GetByCategoryIds(categoryIds []uint64) (entities []*Entity) {
	if len(categoryIds) == 0 {
		return
	}
	builder().
		Where(queryopt.Eq(fieldScopeType, ScopeCategory)).
		Where(queryopt.In(fieldScopeId, categoryIds)).
		Where(queryopt.Eq(fieldStatus, StatusEnabled)).
		Order("id ASC").
		Find(&entities)
	return
}

func GetByScope(scopeType string, scopeId uint64) (entities []*Entity) {
	if scopeType == "" {
		return
	}
	builder().
		Where(queryopt.Eq(fieldScopeType, scopeType)).
		Where(queryopt.Eq(fieldScopeId, scopeId)).
		Where(queryopt.Eq(fieldStatus, StatusEnabled)).
		Order("id ASC").
		Find(&entities)
	return
}

// EnabledScope returns the user's current moderator grants from the shared database.
func EnabledScope(ctx context.Context, userID uint64) (bool, []uint64, error) {
	var rows []struct {
		ScopeType string
		ScopeId   uint64
	}
	err := builder().WithContext(ctx).Model(&Entity{}).
		Where(queryopt.Eq(fieldUserId, userID)).
		Where(queryopt.Eq(fieldStatus, StatusEnabled)).Find(&rows).Error
	if err != nil {
		return false, nil, err
	}
	var categoryIDs []uint64
	for _, row := range rows {
		switch row.ScopeType {
		case ScopeGlobal:
			return true, nil, nil
		case ScopeCategory:
			categoryIDs = append(categoryIDs, row.ScopeId)
		}
	}
	return false, categoryIDs, nil
}

func AllEnabled() (entities []*Entity) {
	builder().
		Where(queryopt.Eq(fieldStatus, StatusEnabled)).
		Order("id ASC").
		Find(&entities)
	return
}

func Delete(entity *Entity) error {
	return builder().Delete(entity).Error
}
