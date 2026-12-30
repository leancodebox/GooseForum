package userPoints

import (
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/pointsRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
)

func Initialize(record pointsRecord.Entity) error {
	db := dbconnect.Connect()
	var exists bool
	err := db.Transaction(func(tx *gorm.DB) error {
		balance := Entity{UserId: record.UserId, CurrentPoints: record.PointsChange}
		if err := tx.Create(&balance).Error; err != nil {
			exists = dbconnect.IsDuplicateKey(tx, err)
			return err
		}
		var user struct{ Id uint64 }
		if err := tx.Model(&users.EntityComplete{}).Where("id = ?", record.UserId).Take(&user).Error; err != nil {
			return err
		}
		return tx.Create(&record).Error
	})
	if exists {
		return nil
	}
	return err
}

func Reward(record pointsRecord.Entity) error {
	if record.SourceID == nil || *record.SourceID == 0 {
		return errors.New("reward source required")
	}
	db := dbconnect.Connect()
	var duplicate bool
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&record).Error; err != nil {
			duplicate = dbconnect.IsDuplicateKey(tx, err)
			return err
		}
		user := tx.Model(&users.EntityComplete{}).Where("id = ?", record.UserId).UpdateColumn("prestige", gorm.Expr("prestige + ?", record.PointsChange))
		if user.Error != nil {
			return user.Error
		}
		if user.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		balance := tx.Model(&Entity{}).Where("user_id = ?", record.UserId).UpdateColumn(fieldCurrentPoints, gorm.Expr("current_points + ?", record.PointsChange))
		if balance.Error != nil {
			return balance.Error
		}
		if balance.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if !duplicate {
		return err
	}
	// A failed insert aborts a PostgreSQL transaction. Verify the conflict after rollback.
	var prior pointsRecord.Entity
	if err := db.Where("action = ? AND source_id = ?", record.Action, *record.SourceID).Take(&prior).Error; err != nil {
		return err
	}
	if prior.UserId != record.UserId || prior.PointsChange != record.PointsChange {
		return errors.New("reward conflicts with existing record")
	}
	return nil
}
