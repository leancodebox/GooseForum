package pageConfig

import (
	"context"
	"encoding/json"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const AISettings = "aiSettings"

const TopicSummarySettings = "topicSummarySettings"

var ErrSettingsConflict = errors.New("settings changed")
var ErrAIConflict = ErrSettingsConflict

// CheckRevision guards outbound requests when a node missed a settings broadcast.
func CheckRevision(ctx context.Context, pageType string, revision uint64) error {
	var row Entity
	if err := builder().WithContext(ctx).Select("config").Where("page_type = ?", pageType).Take(&row).Error; err != nil {
		return err
	}
	var saved struct {
		Revision uint64 `json:"revision"`
	}
	if json.Unmarshal([]byte(row.Config), &saved) != nil || saved.Revision != revision {
		return ErrSettingsConflict
	}
	return nil
}

// Never include credentials in GORM's SQL trace. Compare against the snapshot
// used to merge credentials, not a fresh row that may have rotated them.
func SaveVersionedSettings(pageType, previous, next string) error {
	db := builder().Session(&gorm.Session{Logger: logger.Discard})
	var result *gorm.DB
	if previous == "" {
		result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&Entity{PageType: pageType, Config: next})
	} else {
		result = db.Model(&Entity{}).Where("page_type = ? AND config = ?", pageType, previous).Update("config", next)
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrSettingsConflict
	}
	return nil
}
