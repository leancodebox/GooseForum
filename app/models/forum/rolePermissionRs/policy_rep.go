package rolePermissionRs

import "gorm.io/gorm"

type PolicyGrant struct {
	RoleId       uint64
	PermissionId uint64
}

func PolicyGrants(roleIDs []uint64) ([]PolicyGrant, error) {
	return policyGrantsIn(builder(), roleIDs)
}

func policyGrantsIn(tx *gorm.DB, roleIDs []uint64) ([]PolicyGrant, error) {
	var grants []PolicyGrant
	if len(roleIDs) == 0 {
		return grants, nil
	}
	err := tx.Model(&Entity{}).
		Select("role_permission_rs.role_id", "role_permission_rs.permission_id").
		Joins("JOIN role ON role.id = role_permission_rs.role_id AND role.effective = 1 AND role.deleted_at IS NULL").
		Where("role_permission_rs.role_id IN ? AND role_permission_rs.effective = ?", roleIDs, 1).Find(&grants).Error
	return grants, err
}

func Permissions(roleIDs ...uint64) (map[uint64]map[uint64]bool, error) {
	return PermissionsIn(builder(), roleIDs...)
}

func PermissionsIn(tx *gorm.DB, roleIDs ...uint64) (map[uint64]map[uint64]bool, error) {
	grants, err := policyGrantsIn(tx, roleIDs)
	if err != nil {
		return nil, err
	}
	permissions := map[uint64]map[uint64]bool{}
	for _, grant := range grants {
		if permissions[grant.RoleId] == nil {
			permissions[grant.RoleId] = map[uint64]bool{}
		}
		permissions[grant.RoleId][grant.PermissionId] = true
	}
	return permissions, nil
}

func RolesWithPermission(permissionID uint64) ([]uint64, error) {
	return RolesWithPermissionIn(builder(), permissionID)
}

func RolesWithPermissionIn(tx *gorm.DB, permissionID uint64) ([]uint64, error) {
	var grants []struct{ RoleId uint64 }
	err := tx.Model(&Entity{}).Joins("JOIN role ON role.id = role_permission_rs.role_id AND role.effective = 1 AND role.deleted_at IS NULL").Where("role_permission_rs.permission_id = ? AND role_permission_rs.effective = ?", permissionID, 1).Find(&grants).Error
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, 0, len(grants))
	for _, grant := range grants {
		ids = append(ids, grant.RoleId)
	}
	return ids, nil
}
