package adminwrite

import (
	"errors"
	"maps"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrNoUsableAdministrator = errors.New("no usable administrator")

type Policy struct {
	Actor                    users.RestrictionAccount
	Permissions              map[uint64]map[uint64]bool
	RoleEffective            bool
	RoleExists               bool
	EmailVerificationEnabled bool
}

// All three writes can remove the last administrator. Lock the same oldest
// row even after a soft delete, before reading any policy inputs. SQLite
// serializes writes itself and rejects stale read-to-write upgrades.
func serialized(write func(*gorm.DB) error) error {
	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		var lock struct{ Id uint64 }
		if err := tx.Unscoped().Model(&role.Entity{}).Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Limit(1).Find(&lock).Error; err != nil {
			return err
		}
		return write(tx)
	})
}

func readPolicy(tx *gorm.DB, actorID, roleID, currentRoleID uint64) (Policy, error) {
	var p Policy
	settings, err := pageConfig.SecuritySettingsIn(tx, defaultconfig.GetDefaultSecuritySettingsConfig())
	if err != nil {
		return p, err
	}
	p.EmailVerificationEnabled = settings.EnableEmailVerification
	if actorID != 0 {
		p.Actor, err = users.GetRestrictionAccount(tx, actorID)
		if err != nil {
			return p, err
		}
	}
	if roleID != 0 {
		var r struct{ Effective int }
		result := tx.Model(&role.Entity{}).Where("id = ?", roleID).Limit(1).Find(&r)
		if result.Error != nil {
			return p, result.Error
		}
		p.RoleExists = result.RowsAffected == 1
		p.RoleEffective = r.Effective == 1
	}
	p.Permissions, err = rolePermissionRs.PermissionsIn(tx, p.Actor.RoleId, roleID, currentRoleID)
	return p, err
}

func (p Policy) requireOtherAdmin(tx *gorm.DB, adminID, excludeUser, excludeRole uint64, now time.Time) error {
	ids, err := rolePermissionRs.RolesWithPermissionIn(tx, adminID)
	if err != nil {
		return err
	}
	remaining, err := users.HasNormalAdministratorIn(tx, ids, excludeUser, excludeRole, now, p.EmailVerificationEnabled)
	if err != nil {
		return err
	}
	if !remaining {
		return ErrNoUsableAdministrator
	}
	return nil
}

func SaveSecuritySettings(settings pageConfig.SecurityAndRegistration, adminID uint64) error {
	return serialized(func(tx *gorm.DB) error {
		if settings.EnableEmailVerification {
			p := Policy{EmailVerificationEnabled: true}
			if err := p.requireOtherAdmin(tx, adminID, 0, 0, time.Now()); err != nil {
				return err
			}
		}
		return pageConfig.SaveSecuritySettingsForPolicy(tx, settings)
	})
}

func ChangeAccount(actorID, userID, nextRoleID, adminID uint64, now time.Time, decide func(Policy, users.RestrictionAccount) (users.RestrictionUpdate, error)) error {
	return serialized(func(tx *gorm.DB) error {
		target, err := users.GetRestrictionAccount(tx, userID)
		if err != nil {
			return err
		}
		p, err := readPolicy(tx, actorID, nextRoleID, target.RoleId)
		if err != nil {
			return err
		}
		change, err := decide(p, target)
		if err != nil {
			return err
		}
		pending := change.Activation == users.ActivationPending && (p.EmailVerificationEnabled || target.RequiresEmailVerification)
		if p.Permissions[target.RoleId][adminID] && (!p.Permissions[change.RoleId][adminID] || change.Status != users.RestrictionNormal || pending) {
			if err := p.requireOtherAdmin(tx, adminID, userID, 0, now); err != nil {
				return err
			}
		}
		return users.UpdateRestriction(tx, userID, change)
	})
}

type RoleChange struct {
	Id          uint64
	Name        string
	Permissions map[uint64]bool
	Delete      bool
}

func ChangeRole(actorID, adminID uint64, change RoleChange, now time.Time, authorize func(Policy) error) (uint64, []uint64, error) {
	var members []uint64
	id := change.Id
	err := serialized(func(tx *gorm.DB) error {
		p, err := readPolicy(tx, actorID, id, 0)
		if err != nil {
			return err
		}
		if err := authorize(p); err != nil {
			return err
		}
		if id != 0 && !p.RoleExists {
			return gorm.ErrRecordNotFound
		}
		current := p.Permissions[id]
		if current[adminID] && !change.Permissions[adminID] {
			if err := p.requireOtherAdmin(tx, adminID, 0, id, now); err != nil {
				return err
			}
		}

		switch {
		case change.Delete:
			if err := tx.Delete(&role.Entity{}, id).Error; err != nil {
				return err
			}
		case id == 0:
			r := role.Entity{RoleName: change.Name, Effective: 1}
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
			id = r.Id
		default:
			if err := tx.Model(&role.Entity{}).Where("id = ?", id).Update("role_name", change.Name).Error; err != nil {
				return err
			}
			if maps.Equal(current, change.Permissions) {
				return nil
			}
		}
		if change.Id != 0 {
			if err := tx.Where("role_id = ?", id).Delete(&rolePermissionRs.Entity{}).Error; err != nil {
				return err
			}
		}
		if !change.Delete {
			grants := make([]rolePermissionRs.Entity, 0, len(change.Permissions))
			for permissionID := range change.Permissions {
				grants = append(grants, rolePermissionRs.Entity{RoleId: id, PermissionId: permissionID, Effective: 1})
			}
			if err := tx.Create(&grants).Error; err != nil {
				return err
			}
		}
		if change.Id == 0 {
			return nil
		}
		if err := tx.Model(&users.EntityComplete{}).Where("role_id = ?", id).Pluck("id", &members).Error; err != nil || len(members) == 0 {
			return err
		}
		fields := map[string]any{"token_version": gorm.Expr("token_version + 1")}
		if change.Delete {
			fields["role_id"] = 0
		}
		return tx.Model(&users.EntityComplete{}).Where("role_id = ?", id).Updates(fields).Error
	})
	if err != nil {
		return 0, nil, err
	}
	return id, members, nil
}
