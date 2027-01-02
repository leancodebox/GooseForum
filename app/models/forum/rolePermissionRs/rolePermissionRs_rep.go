package rolePermissionRs

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
)

func create(entity *Entity) int64 {
	result := builder().Create(entity)
	return result.RowsAffected
}

func save(entity *Entity) int64 {
	result := builder().Save(entity)
	return result.RowsAffected
}

func SaveOrCreateById(entity *Entity) int64 {
	if entity.Id == 0 {
		return create(entity)
	}

	return save(entity)
}

func Save(entity *Entity) error {
	return builder().Save(entity).Error
}

//func saveAll(entities []*Entity) int64 {
//	result := builder().Save(entities)
//	return result.RowsAffected
//}

func DeleteEntity(entity *Entity) int64 {
	result := builder().Delete(entity)
	return result.RowsAffected
}

func GetRsByRoleIdAndPermission(roleId, permissionId uint64) (entities Entity) {
	builder().
		Where(queryopt.Eq(fieldRoleId, roleId)).
		Where(queryopt.Eq(fieldPermissionId, permissionId)).
		First(&entities)
	return
}

func GetRsByRoleId(roleIds uint64) (entities []*Entity) {
	builder().Where(queryopt.Eq(fieldRoleId, roleIds)).Find(&entities)
	return
}

func GetRsByRoleIds(roleIds []uint64) (entities []*Entity) {
	builder().Where(queryopt.In(fieldRoleId, roleIds)).Find(&entities)
	return
}

func ActivePermissions(ctx context.Context, roleIDs []uint64) (map[uint64][]uint64, error) {
	rows, err := policyGrantsIn(builder().WithContext(ctx), roleIDs)
	if err != nil {
		return nil, err
	}
	result := make(map[uint64][]uint64, len(roleIDs))
	for _, row := range rows {
		result[row.RoleId] = append(result[row.RoleId], row.PermissionId)
	}
	return result, nil
}

func GetRsGroupByRoleIds(roleIds []uint64) map[uint64][]uint64 {
	result, _ := ActivePermissions(context.Background(), roleIds)
	return result
}
