package accesswrite

import (
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CategoryRestrictionConflictError struct {
	TopicCount int64
}

func (err *CategoryRestrictionConflictError) Error() string {
	return "category is used by multi-category topics"
}

func SaveCategoryWithDefaults(entity *category.Entity, create bool, kind *category.Type, autoCloseDays *int) ([]uint64, error) {
	invalidatedGroupIDs := make([]uint64, 0, 2)
	err := dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		var previous category.Entity
		if !create {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "category_type", "auto_close_days").First(&previous, entity.Id).Error; err != nil {
				return err
			}
			entity.CategoryType, entity.AutoCloseDays = previous.CategoryType, previous.AutoCloseDays
		}
		if kind != nil {
			entity.CategoryType = *kind
		}
		if autoCloseDays != nil {
			entity.AutoCloseDays = *autoCloseDays
		}
		if !entity.IsQuestion() {
			entity.AutoCloseDays = 0
		}
		if !create {
			if err := tx.Model(entity).Select("name", "desc", "icon", "color", "slug", "sort", "category_type", "auto_close_days").Updates(entity).Error; err != nil {
				return err
			}
			if previous.AutoCloseDays > 0 && entity.AutoCloseDays == 0 {
				return topictimers.CancelCategory(tx, entity.Id)
			}
			return nil
		}
		if err := tx.Create(entity).Error; err != nil {
			return err
		}
		var groups []accessGroups.Entity
		if err := tx.Where("system_key IN ? AND status = ?", []string{accessGroups.SystemKeyEveryone, accessGroups.SystemKeyRegistered}, accessGroups.StatusEnabled).Find(&groups).Error; err != nil {
			return err
		}
		levels := map[string]int8{accessGroups.SystemKeyEveryone: categoryGroupPermissions.PermissionRead, accessGroups.SystemKeyRegistered: categoryGroupPermissions.PermissionCreate}
		rows := make([]categoryGroupPermissions.Entity, 0, 2)
		for _, group := range groups {
			if group.SystemKey == nil || levels[*group.SystemKey] == 0 {
				continue
			}
			invalidatedGroupIDs = append(invalidatedGroupIDs, group.Id)
			rows = append(rows, categoryGroupPermissions.Entity{CategoryId: entity.Id, AccessGroupId: group.Id, PermissionLevel: levels[*group.SystemKey], Status: categoryGroupPermissions.StatusEnabled})
		}
		if len(rows) != 2 {
			return errors.New("required system access groups are missing")
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "category_id"}, {Name: "access_group_id"}},
			DoNothing: true,
		}).Create(&rows).Error
	})
	return invalidatedGroupIDs, err
}

func DeleteCategory(entity *category.Entity) error {
	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("category_id = ?", entity.Id).Delete(&categoryGroupPermissions.Entity{}).Error; err != nil {
			return err
		}
		return tx.Delete(entity).Error
	})
}

func ReplaceCategoryGrants(categoryID uint64, canonical map[uint64]int8) error {
	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		everyoneID, publicCategories, err := categoryGroupPermissions.LockPublicCategoryStateWithDB(tx, []uint64{categoryID})
		if err != nil {
			return err
		}
		_, currentlyPublic := publicCategories[categoryID]
		willBePublic := canonical[everyoneID] >= categoryGroupPermissions.PermissionRead
		if currentlyPublic && !willBePublic {
			counts, err := topicCategoryIndex.MultiCategoryTopicCountsWithDB(tx, []uint64{categoryID})
			if err != nil {
				return err
			}
			if counts[categoryID] > 0 {
				return &CategoryRestrictionConflictError{TopicCount: counts[categoryID]}
			}
		}
		if err := tx.Model(&categoryGroupPermissions.Entity{}).Where("category_id = ?", categoryID).
			Updates(map[string]any{"status": categoryGroupPermissions.StatusDisabled, "permission_level": 0}).Error; err != nil {
			return err
		}
		rows := make([]categoryGroupPermissions.Entity, 0, len(canonical))
		for groupID, level := range canonical {
			if level == 0 {
				continue
			}
			rows = append(rows, categoryGroupPermissions.Entity{CategoryId: categoryID, AccessGroupId: groupID, PermissionLevel: level, Status: categoryGroupPermissions.StatusEnabled})
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "category_id"}, {Name: "access_group_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"permission_level", "status", "updated_at"}),
		}).Create(&rows).Error
	})
}
