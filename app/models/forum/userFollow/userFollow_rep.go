package userFollow

import (
	"errors"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SetFollowed(userID, targetID uint64, followed bool) (string, bool, error) {
	var username string
	var changed bool
	err := dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		// Seed an inactive relation without relying on dialect-specific upsert counts.
		status := 0
		if followed {
			status = 1
			now := time.Now()
			if err := tx.Model(&Entity{}).Clauses(clause.OnConflict{DoNothing: true}).Create(map[string]any{
				fieldUserId: userID, fieldFollowUserId: targetID, fieldStatus: 0, fieldCreatedAt: now, fieldUpdatedAt: now,
			}).Error; err != nil {
				return err
			}
		}
		transition := tx.Model(&Entity{}).Where("user_id = ? AND follow_user_id = ? AND status <> ?", userID, targetID, status).Update(fieldStatus, status)
		if transition.Error != nil {
			return transition.Error
		}
		var identities []users.Identity
		if err := tx.Model(&users.EntityComplete{}).Where("id IN ?", []uint64{userID, targetID}).Find(&identities).Error; err != nil {
			return err
		}
		if len(identities) == 0 || userID != targetID && len(identities) != 2 {
			return gorm.ErrRecordNotFound
		}
		for _, u := range identities {
			if u.Id == userID {
				username = u.Username
			}
		}
		if transition.RowsAffected == 0 {
			return nil
		}
		adjust := func(id uint64, column string) error {
			value := gorm.Expr(column + " + 1")
			if !followed {
				value = gorm.Expr("CASE WHEN " + column + " > 0 THEN " + column + " - 1 ELSE 0 END")
			}
			update := tx.Model(&userStatistics.Entity{}).Where("user_id = ?", id).Update(column, value)
			if update.Error != nil {
				return update.Error
			}
			if update.RowsAffected != 1 {
				return errors.New("missing follow statistics")
			}
			return nil
		}
		// Reciprocal follows must update statistics in the same order.
		first, second := userID, targetID
		a, b := "following_count", "follower_count"
		if first > second {
			first, second = second, first
			a, b = b, a
		}
		if err := adjust(first, a); err != nil {
			return err
		}
		if err := adjust(second, b); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return username, changed && err == nil, err
}

func GetByUserId(userId, followUserId uint64) (entity Entity) {
	builder().Where(queryopt.Eq(fieldUserId, userId)).Where(queryopt.Eq(fieldFollowUserId, followUserId)).First(&entity)
	return
}

// IsFollowing reports whether userId follows followUserId.
func IsFollowing(userId, followUserId uint64) bool {
	if userId == 0 || followUserId == 0 {
		return false
	}
	var count int64
	builder().Where(queryopt.Eq(fieldUserId, userId)).
		Where(queryopt.Eq(fieldFollowUserId, followUserId)).
		Where(queryopt.Eq(fieldStatus, 1)).
		Count(&count)
	return count > 0
}

// GetFollowingList returns followed users for a page.
func GetFollowingList(userId uint64, page, pageSize int) []*users.EntityComplete {
	return listUsersByRelation(userId, page, pageSize, fieldUserId, fieldFollowUserId)
}

// GetFollowerList returns followers for a page.
func GetFollowerList(userId uint64, page, pageSize int) []*users.EntityComplete {
	return listUsersByRelation(userId, page, pageSize, fieldFollowUserId, fieldUserId)
}

func listUsersByRelation(userId uint64, page, pageSize int, ownerField, selectedField string) []*users.EntityComplete {
	offset := (page - 1) * pageSize
	var userIDs []uint64
	builder().Select(selectedField).Where(queryopt.Eq(ownerField, userId)).Where(queryopt.Eq(fieldStatus, 1)).Offset(offset).Limit(pageSize).Order(fieldCreatedAt+" DESC").Order(pid+" DESC").Pluck(selectedField, &userIDs)

	if len(userIDs) > 0 {
		return orderUsersByIDs(users.GetByIds(userIDs), userIDs)
	}
	return nil
}

func orderUsersByIDs(items []*users.EntityComplete, ids []uint64) []*users.EntityComplete {
	byID := make(map[uint64]*users.EntityComplete, len(items))
	for _, item := range items {
		if item != nil {
			byID[item.Id] = item
		}
	}
	result := make([]*users.EntityComplete, 0, len(items))
	for _, id := range ids {
		if item := byID[id]; item != nil {
			result = append(result, item)
		}
	}
	return result
}
