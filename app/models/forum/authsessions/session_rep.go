package authsessions

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
)

func ExcessTokens(userID uint64, now time.Time, limit int) ([]Token, error) {
	var tokens []Token
	err := builder().Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).
		Order("last_seen_at DESC, id DESC").Offset(limit).Find(&tokens).Error
	return tokens, err
}

func RenewToken(id uint64, now, expiry time.Time) (bool, error) {
	result := builder().Model(&Token{}).Where("id = ? AND revoked_at IS NULL AND expires_at > ? AND expires_at < ?", id, now, expiry).
		Update("expires_at", expiry)
	return result.RowsAffected > 0, result.Error
}

func TouchToken(id uint64, threshold, now time.Time) (bool, error) {
	result := builder().Model(&Token{}).Where("id = ? AND revoked_at IS NULL AND last_seen_at < ?", id, threshold).Update("last_seen_at", now)
	return result.RowsAffected > 0, result.Error
}

type SessionAccount struct {
	Session Token              `gorm:"embedded"`
	Account users.AccountState `gorm:"embedded;embeddedPrefix:account_"`
}

func ActiveSessionAccounts(ctx context.Context, hashes []string) (map[string]SessionAccount, error) {
	var rows []SessionAccount
	err := builder().WithContext(ctx).Model(&Token{}).
		Select(`user_auth_tokens.*, u.id AS account_id, u.role_id AS account_role_id,
 u.created_at AS account_created_at, u.token_version AS account_token_version,
 u.trust_level AS account_trust_level, u.trust_level_locked AS account_trust_level_locked,
 u.is_activated AS account_is_activated, u.requires_email_verification AS account_requires_email_verification,
 u.restriction_status AS account_restriction_status, u.restriction_until AS account_restriction_until,
 u.restriction_reason AS account_restriction_reason`).
		Joins("JOIN users u ON u.id = user_auth_tokens.user_id AND u.deleted_at IS NULL AND u.token_version = user_auth_tokens.token_version").
		Where("user_auth_tokens.token_hash IN ? AND user_auth_tokens.revoked_at IS NULL AND user_auth_tokens.expires_at > ?", hashes, time.Now()).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]SessionAccount, len(rows))
	for _, row := range rows {
		result[row.Session.TokenHash] = row
	}
	return result, nil
}

func GetTokenByHash(hash string) (Token, error) {
	var token Token
	err := builder().Where("token_hash = ?", hash).First(&token).Error
	return token, err
}

func GetUserToken(userID, id uint64) (Token, error) {
	var token Token
	err := builder().Where("id = ? AND user_id = ?", id, userID).First(&token).Error
	return token, err
}

func RevokeToken(userID, id uint64, now time.Time) (bool, error) {
	result := builder().Model(&Token{}).Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).Update("revoked_at", now)
	return result.RowsAffected == 1, result.Error
}

func RevokeOtherTokens(ctx context.Context, userID, currentID uint64, now time.Time) error {
	return builder().WithContext(ctx).Model(&Token{}).
		Where("user_id = ? AND id <> ? AND revoked_at IS NULL", userID, currentID).
		Update("revoked_at", now).Error
}

func ListUserTokens(userID, version uint64, now time.Time) ([]Token, error) {
	var tokens []Token
	err := builder().Where("user_id = ? AND token_version = ? AND revoked_at IS NULL AND expires_at > ?", userID, version, now).
		Order("last_seen_at DESC, id DESC").Find(&tokens).Error
	return tokens, err
}

const CleanupBatchSize = 500

func CleanupTokens(cutoff time.Time) error {
	return deleteExpiredInBatches(builder(), &Token{}, "expires_at < ? OR revoked_at < ?", cutoff, cutoff)
}

func CleanupLogs(cutoff time.Time) error {
	return deleteExpiredInBatches(logBuilder(), &Log{}, "created_at < ?", cutoff)
}

func deleteExpiredInBatches(db *gorm.DB, model any, condition string, args ...any) error {
	type expiredID struct{ Id uint64 }
	for {
		var rows []expiredID
		if err := db.Session(&gorm.Session{}).Model(model).Where(condition, args...).Order("id").Limit(CleanupBatchSize).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		ids := make([]uint64, len(rows))
		for index, row := range rows {
			ids[index] = row.Id
		}
		if err := db.Session(&gorm.Session{}).Where("id IN ?", ids).Delete(model).Error; err != nil {
			return err
		}
		if len(ids) < CleanupBatchSize {
			return nil
		}
	}
}
