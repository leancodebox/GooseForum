package accesswrite

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"gorm.io/gorm"
)

func DeleteGroup(group *accessGroups.Entity) ([]uint64, error) {
	var userIDs []uint64
	err := dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&accessGroupMembers.Entity{}).Where("access_group_id = ?", group.Id).Pluck("user_id", &userIDs).Error; err != nil {
			return err
		}
		if err := tx.Where("access_group_id = ?", group.Id).Delete(&accessGroupMembers.Entity{}).Error; err != nil {
			return err
		}
		if err := tx.Where("access_group_id = ?", group.Id).Delete(&categoryGroupPermissions.Entity{}).Error; err != nil {
			return err
		}
		return tx.Delete(group).Error
	})
	return userIDs, err
}
