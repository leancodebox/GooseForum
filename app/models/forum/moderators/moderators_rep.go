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

type Scope struct {
	Global      bool
	CategoryIDs []uint64
}

func EnabledScopes(ctx context.Context, userIDs []uint64) (map[uint64]Scope, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return enabledScopes(ctx, userIDs)
}

func AllEnabledScopes(ctx context.Context) (map[uint64]Scope, error) {
	return enabledScopes(ctx, nil)
}

func enabledScopes(ctx context.Context, userIDs []uint64) (map[uint64]Scope, error) {
	var rows []struct {
		UserId    uint64
		ScopeType string
		ScopeId   uint64
	}
	q := builder().WithContext(ctx).Model(&Entity{})
	if userIDs != nil {
		q = q.Where(queryopt.In(fieldUserId, userIDs))
	} else {
		q = q.Order("id ASC")
	}
	err := q.
		Where(queryopt.Eq(fieldStatus, StatusEnabled)).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	scopes := make(map[uint64]Scope)
	for _, row := range rows {
		scope := scopes[row.UserId]
		switch row.ScopeType {
		case ScopeGlobal:
			scope = Scope{Global: true}
		case ScopeCategory:
			if !scope.Global {
				scope.CategoryIDs = append(scope.CategoryIDs, row.ScopeId)
			}
		}
		if row.UserId != 0 && (scope.Global || len(scope.CategoryIDs) > 0) {
			scopes[row.UserId] = scope
		}
	}
	return scopes, nil
}

func Delete(entity *Entity) error {
	return builder().Delete(entity).Error
}
