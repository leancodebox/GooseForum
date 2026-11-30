package topicservice

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProcessDueTimers runs one bounded batch. Candidates may have changed since the scan.
func ProcessDueTimers(ctx context.Context) error {
	db := dbconnect.Connect().WithContext(ctx)
	due, err := topictimers.Due(db, time.Now(), 100)
	if err != nil {
		return err
	}
	for _, candidate := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := processTimer(db, candidate, time.Now()); err != nil {
			slog.Error("process topic timer", "id", candidate.ID, "topic", candidate.TopicID, "err", err)
		}
	}
	return nil
}

func processTimer(db *gorm.DB, candidate topictimers.Timer, now time.Time) error {
	closed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		topic, err := solutions.LockTopic(tx, candidate.TopicID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Where("id = ? AND topic_id = ?", candidate.ID, candidate.TopicID).Delete(&topictimers.Timer{}).Error
		}
		if err != nil {
			return err
		}
		// Category edits hold an exclusive lock while cancelling their outstanding plans.
		var main category.Entity
		err = tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&main, topic.MainCategoryId).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return topictimers.Cancel(tx, topic.Id)
		}
		if err != nil {
			return err
		}
		var timer topictimers.Timer
		err = tx.Where("id = ? AND topic_id = ? AND action = ? AND execute_at <= ?", candidate.ID, topic.Id, topictimers.Close, now.UTC()).Take(&timer).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var solution solutions.Solution
		err = tx.Where("topic_id = ? AND topic_timer_id = ?", topic.Id, timer.ID).Take(&solution).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Delete(&timer).Error
		}
		if err != nil {
			return err
		}
		if !main.IsQuestion() || main.AutoCloseDays == 0 || !topic.IsPublished() || topic.DiscussionState != topics.DiscussionOpen {
			return topictimers.Cancel(tx, topic.Id)
		}
		// Visibility changes can precede the update of topics.last_posted_at. Read the
		// latest public reply here so reply creation and ordinary page reads stay unchanged.
		var latest struct{ CreatedAt time.Time }
		if err := tx.Model(&posts.Entity{}).Select("created_at").Where("topic_id = ? AND post_no > 1 AND process_status = 0", topic.Id).Order("created_at DESC").Limit(1).Find(&latest).Error; err != nil {
			return err
		}
		base := solution.CreatedAt
		if latest.CreatedAt.After(base) {
			base = latest.CreatedAt
		}
		deadline := base.UTC().Add(time.Duration(timer.DurationMinutes) * time.Minute)
		if deadline.After(now) {
			return tx.Model(&timer).Update("execute_at", deadline).Error
		}
		changed, err := topics.ChangeDiscussionWithDB(tx, topic, topics.DiscussionClosedByManager)
		if err != nil {
			return err
		}
		if !changed {
			return ErrVersionConflict
		}
		const action = "topicDiscussionAutoClosed"
		if err := moderationLog.CreateWithDB(tx, &moderationLog.Entity{Action: action, SubjectType: moderationLog.SubjectTopic, SubjectId: topic.Id, Payload: moderationLog.Payload{MessageCode: action, Params: map[string]any{"topicId": topic.Id, "title": topic.Title, "timerId": timer.ID}}}); err != nil {
			return err
		}
		closed = true
		return topictimers.Cancel(tx, topic.Id)
	})
	if err == nil && closed {
		hotdataserve.ClearTopicListCache()
	}
	return err
}
