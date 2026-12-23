package topictimers

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
)

const Close = 1

type Timer struct {
	ID              uint64    `gorm:"primaryKey;index:idx_topic_timers_due,priority:2"`
	TopicID         uint64    `gorm:"not null;uniqueIndex:uq_topic_timer_action,priority:1"`
	Action          uint8     `gorm:"not null;uniqueIndex:uq_topic_timer_action,priority:2;check:action = 1"`
	ExecuteAt       time.Time `gorm:"not null;index:idx_topic_timers_due,priority:1"`
	DurationMinutes int       `gorm:"not null;check:duration_minutes > 0"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Topic           *topics.Entity `gorm:"foreignKey:TopicID;constraint:OnDelete:CASCADE"`
}

func (Timer) TableName() string { return "topic_timers" }

func Due(ctx context.Context, now time.Time, limit int) ([]Timer, error) {
	return DueWithDB(dbconnect.Connect().WithContext(ctx), now, limit)
}

func DueWithDB(db *gorm.DB, now time.Time, limit int) ([]Timer, error) {
	var rows []Timer
	err := db.Select("id", "topic_id").Where("execute_at <= ?", now.UTC()).Order("execute_at, id").Limit(limit).Find(&rows).Error
	return rows, err
}

// Cancel closes the association explicitly even on connections with FK enforcement disabled.
func Cancel(tx *gorm.DB, topicID uint64) error {
	return cancelMatching(tx, "topic_id = ?", topicID)
}

func CancelCategory(tx *gorm.DB, categoryID uint64) error {
	topicsInCategory := tx.Model(&topics.Entity{}).Select("id").Where("main_category_id = ?", categoryID)
	return cancelMatching(tx, "topic_id IN (?)", topicsInCategory)
}

func cancelMatching(tx *gorm.DB, predicate string, value any) error {
	if err := tx.Table("topic_solutions").Where(predicate, value).Where("topic_timer_id IS NOT NULL").UpdateColumn("topic_timer_id", nil).Error; err != nil {
		return err
	}
	return tx.Where(predicate, value).Where("action = ?", Close).Delete(&Timer{}).Error
}
