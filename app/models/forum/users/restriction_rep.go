package users

import (
	"time"

	"gorm.io/gorm"
)

// ViewerState includes subscription eligibility without a second layout query.
func ViewerState(userID uint64, mailEnabled bool) (AccountState, bool, error) {
	if !mailEnabled {
		s, err := GetAccountState(userID)
		return s, false, err
	}
	var row struct {
		AccountState
		Subscribed bool
	}
	err := builder().Model(&EntityComplete{}).
		Select("users.role_id, users.is_activated, users.requires_email_verification, users.trust_level, users.restriction_status, users.restriction_until, users.restriction_reason, EXISTS (SELECT 1 FROM notification_mail_state n WHERE n.user_id = users.id AND n.enabled = ? AND n.address = users.email) AS subscribed", true).
		Where("users.id = ?", userID).Take(&row).Error
	return row.AccountState, row.Subscribed, err
}

func GetAccountState(userID uint64) (AccountState, error) {
	var state AccountState
	err := builder().Model(&EntityComplete{}).Where("id = ?", userID).First(&state).Error
	return state, err
}

type RestrictionAccount struct {
	Id                        uint64
	RoleId                    uint64
	RestrictionStatus         string
	RestrictionUntil          *time.Time
	RestrictionReason         string
	IsActivated               int8
	RequiresEmailVerification bool
}

func (user RestrictionAccount) EffectiveRestriction(now time.Time) string {
	return effectiveRestriction(user.RestrictionStatus, user.RestrictionUntil, now)
}

func GetRestrictionAccount(tx *gorm.DB, userID uint64) (RestrictionAccount, error) {
	var account RestrictionAccount
	err := tx.Model(&EntityComplete{}).Where("id = ?", userID).First(&account).Error
	return account, err
}

func AccountsInRoles(roleIDs []uint64) ([]AccountState, error) {
	var accounts []AccountState
	if len(roleIDs) == 0 {
		return accounts, nil
	}
	err := builder().Model(&EntityComplete{}).Where("role_id IN ?", roleIDs).Order("id").Find(&accounts).Error
	return accounts, err
}

func HasNormalAdministrator(roleIDs []uint64, excludeUserID, excludeRoleID uint64, now time.Time, verificationEnabled bool) (bool, error) {
	return HasNormalAdministratorIn(builder(), roleIDs, excludeUserID, excludeRoleID, now, verificationEnabled)
}

func HasNormalAdministratorIn(db *gorm.DB, roleIDs []uint64, excludeUserID, excludeRoleID uint64, now time.Time, verificationEnabled bool) (bool, error) {
	if len(roleIDs) == 0 {
		return false, nil
	}
	query := db.Model(&EntityComplete{}).Where("role_id IN ?", roleIDs).
		Where("restriction_status IN ? OR restriction_until <= ?", []string{RestrictionNormal, ""}, now)
	if verificationEnabled {
		query = query.Where("is_activated <> ?", ActivationPending)
	} else {
		query = query.Where("requires_email_verification = ? OR is_activated <> ?", false, ActivationPending)
	}
	if excludeUserID != 0 {
		query = query.Where("id <> ?", excludeUserID)
	}
	if excludeRoleID != 0 {
		query = query.Where("role_id <> ?", excludeRoleID)
	}
	var account struct{ Id uint64 }
	result := query.Limit(1).Find(&account)
	return result.RowsAffected > 0, result.Error
}

type RestrictionUpdate struct {
	RoleId         uint64
	Activation     int8
	Status         string
	Until          *time.Time
	Reason         string
	RevokeSessions bool
}

func UpdateRestriction(tx *gorm.DB, userID uint64, change RestrictionUpdate) error {
	fields := map[string]any{"role_id": change.RoleId, "is_activated": change.Activation, "restriction_status": change.Status, "restriction_until": change.Until, "restriction_reason": change.Reason}
	if change.RevokeSessions {
		fields["token_version"] = gorm.Expr("token_version + 1")
	}
	return tx.Model(&EntityComplete{}).Where("id = ?", userID).Updates(fields).Error
}
