package accessGroupMembers

import (
	"errors"
	"sync"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MaxActiveCustomGroups = 32

var (
	ErrInvalidMember       = errors.New("invalid access group member")
	ErrTooManyActiveGroups = errors.New("user exceeds active access group limit")
	membershipWriteLocks   [256]sync.Mutex
)

func checkCapacity(tx *gorm.DB, userID uint64) error {
	count, err := CountActiveCustomGroupsByUserWithDB(tx, userID)
	if err != nil {
		return err
	}
	if count >= MaxActiveCustomGroups {
		return ErrTooManyActiveGroups
	}
	return nil
}

func Activate(groupID, userID uint64, role string, actorID uint64) (Entity, error) {
	lock := membershipWriteLock(userID)
	lock.Lock()
	defer lock.Unlock()
	var entity Entity
	err := dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		if err := lockMembershipUser(tx, userID); err != nil {
			return err
		}
		findErr := tx.Where("access_group_id = ? AND user_id = ?", groupID, userID).First(&entity).Error
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if entity.Id == 0 || entity.Status != StatusEnabled {
			if err := checkCapacity(tx, userID); err != nil {
				return err
			}
		}
		entity.AccessGroupId = groupID
		entity.UserId = userID
		entity.MemberRole = role
		entity.Status = StatusEnabled
		if entity.CreatedBy == 0 {
			entity.CreatedBy = actorID
		}
		return tx.Save(&entity).Error
	})
	return entity, err
}

func ReviewApplication(groupID, memberID uint64, approve bool) (uint64, error) {
	var candidate Entity
	err := builder().Select("user_id").Where("id = ? AND access_group_id = ? AND status = ?", memberID, groupID, StatusPending).Take(&candidate).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrInvalidMember
	}
	if err != nil {
		return 0, err
	}
	userID := candidate.UserId
	lock := membershipWriteLock(userID)
	lock.Lock()
	defer lock.Unlock()
	if !approve {
		return userID, decide(builder(), groupID, memberID, userID, StatusDisabled)
	}
	err = dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		if err := lockMembershipUser(tx, userID); err != nil {
			return err
		}
		if err := checkCapacity(tx, userID); err != nil {
			return err
		}
		return decide(tx, groupID, memberID, userID, StatusEnabled)
	})
	return userID, err
}

func decide(tx *gorm.DB, groupID, memberID, userID uint64, status int8) error {
	result := tx.Model(&Entity{}).Where("id = ? AND access_group_id = ? AND user_id = ? AND status = ?", memberID, groupID, userID, StatusPending).Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrInvalidMember
	}
	return nil
}

func membershipWriteLock(userID uint64) *sync.Mutex {
	return &membershipWriteLocks[userID%uint64(len(membershipWriteLocks))]
}

func lockMembershipUser(tx *gorm.DB, userID uint64) error {
	if tx.Dialector.Name() == "sqlite" {
		result := tx.Model(&users.EntityComplete{}).Where("id = ?", userID).UpdateColumn("id", gorm.Expr("id"))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrInvalidMember
		}
		return nil
	}
	var user users.EntityComplete
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidMember
		}
		return err
	}
	return nil
}
