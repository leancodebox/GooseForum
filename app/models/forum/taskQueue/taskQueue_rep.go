package taskQueue

import (
	"time"

	"gorm.io/gorm"
)

func Create(entity *Entity) error {
	return builder().Create(entity).Error
}

const InteractionDigest = "interaction_digest"

const retryInterval = 5 * time.Second

func available(now time.Time) *gorm.DB {
	return builder().Where("status = ? OR (status = ? AND (processed_at IS NULL OR processed_at <= ?))", StatusPending, StatusRetrying, now.Add(-retryInterval))
}

func GetPendingTasks(limit int) ([]*Entity, error) {
	var tasks []*Entity
	err := available(time.Now()).
		Order("CASE WHEN type = '" + InteractionDigest + "' THEN 1 ELSE 0 END, id ASC").
		Limit(limit).Find(&tasks).Error
	return tasks, err
}

// Recheck both eligibility and attempt number: a stale batch may outlive a retry.
func Claim(task *Entity) (bool, error) {
	now := time.Now()
	result := available(now).Where("id = ? AND retry_count = ?", task.Id, task.RetryCount).Updates(map[string]any{
		"status":       StatusRunning,
		"processed_at": now,
	})
	return result.RowsAffected == 1, result.Error
}

// UpdateStatus 更新任务状态
func UpdateStatus(id uint64, status uint8, err error) error {
	updates := map[string]any{
		"status":       status,
		"processed_at": time.Now(),
	}
	if err != nil {
		updates["last_error"] = err.Error()
	}
	if status == StatusRetrying {
		updates["retry_count"] = gorm.Expr("retry_count + 1")
	}
	return builder().Where("id = ?", id).Updates(updates).Error
}

// Retry resets a failed task so an authorized caller can explicitly requeue it.
func Retry(id uint64, taskType string) (bool, error) {
	result := builder().Where("id = ? AND type = ? AND status = ?", id, taskType, StatusFailed).Updates(map[string]any{
		"status":       StatusPending,
		"retry_count":  0,
		"last_error":   "",
		"processed_at": time.Time{},
	})
	return result.RowsAffected == 1, result.Error
}
