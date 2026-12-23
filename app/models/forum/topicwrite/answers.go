package topicwrite

import (
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrNotQuestion = errors.New("invalid question action or category")

// Check permissions against the locked topic, including its current main category.
func ChangeAnswer(userID, topicID, postID uint64, action string, authorize func(*topics.Entity) error) error {
	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		topic, err := solutions.LockTopic(tx, topicID)
		if err != nil {
			return err
		}
		if err := authorize(&topic); err != nil {
			return err
		}
		var main category.Entity
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&main, topic.MainCategoryId).Error; err != nil {
			return err
		}
		if !main.IsQuestion() {
			return ErrNotQuestion
		}
		switch action {
		case "accept":
			days := main.AutoCloseDays
			if topic.DiscussionState != topics.DiscussionOpen {
				days = 0
			}
			return solutions.Accept(tx, topicID, userID, postID, days)
		case "revoke":
			return solutions.RemovePost(tx, topicID, postID)
		default:
			return ErrNotQuestion
		}
	})
}
