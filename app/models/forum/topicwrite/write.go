package topicwrite

import (
	"errors"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topicrank"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FirstPostWrite struct {
	Topic           *topics.Entity
	FirstPost       *posts.Entity
	CategoryIDs     []uint64
	Create          bool
	ExpectedVersion *uint64
	ReviewOnly      bool
}

var ErrVersionConflict = errors.New("content changed; reload before reviewing")

func SaveTopicAndFirstPost(input FirstPostWrite) error {
	return saveTopicAndFirstPostWithDB(dbconnect.Connect(), input)
}

func saveTopicAndFirstPostWithDB(conn *gorm.DB, input FirstPostWrite) error {
	if conn == nil || input.Topic == nil || input.FirstPost == nil {
		return errors.New("topic and first post are required")
	}
	categoryIDs, err := topicCategoryIndex.CanonicalTopicCategoryIDs(input.CategoryIDs)
	if err != nil {
		return err
	}
	oldPublished := false
	oldCategoryIDs := []uint64{}
	var previousPost posts.Entity
	if err := conn.Transaction(func(tx *gorm.DB) error {
		if !input.Create {
			var stored topics.Entity
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				First(&stored, input.Topic.Id).Error; err != nil {
				return err
			}
			if input.ExpectedVersion != nil && stored.ModerationVersion != *input.ExpectedVersion {
				return ErrVersionConflict
			}
			oldPublished = isCountedTopic(&stored)
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&previousPost, input.FirstPost.Id).Error; err != nil {
				return err
			}
			// A summary can finish after the editor loaded the topic. Keep the locked
			// value when neither the source nor its Markdown grammar has changed.
			if stored.PublishedAt != nil && stored.Excerpt != "" && previousPost.Content == input.FirstPost.Content && previousPost.SourceVersion == input.FirstPost.SourceVersion {
				input.Topic.Excerpt = stored.Excerpt
			}
			if input.ReviewOnly {
				// A moderator can block the first post separately from the topic.
				if previousPost.ProcessStatus == 1 && previousPost.ModerationStatus != "pending" && previousPost.ModerationStatus != "rejected" && previousPost.ModerationStatus != "denied" {
					input.FirstPost.ProcessStatus = 1
				}
				input.FirstPost.ModerationVersion = previousPost.ModerationVersion + 1
				// Keep counters, categories, pinning and manual blocks changed while the
				// worker was matching text. Only reviewed content and its state may change.
				reviewed := *input.Topic
				stored.Title, stored.Excerpt, stored.FirstImageURL = reviewed.Title, reviewed.Excerpt, reviewed.FirstImageURL
				stored.Status, stored.ModerationStatus = reviewed.Status, reviewed.ModerationStatus
				stored.ModerationReason, stored.ModeratedAt, stored.ModerationVersion = reviewed.ModerationReason, reviewed.ModeratedAt, reviewed.ModerationVersion
				*input.Topic = stored
				categoryIDs = stored.CategoryIds
			}
			if stored.MainCategoryId != categoryIDs[0] {
				if err := topictimers.Cancel(tx, stored.Id); err != nil {
					return err
				}
			}
			input.Topic.ProcessStatus = stored.ProcessStatus
			var err error
			oldCategoryIDs, err = topicCategoryIndex.ActiveCategoryIDsByTopicWithDB(tx, input.Topic.Id)
			if err != nil {
				return err
			}
		}
		if err := categoryGroupPermissions.ValidateRestrictedCategorySelectionWithDB(tx, categoryIDs); err != nil {
			return err
		}
		input.Topic.CategoryIds = append([]uint64(nil), categoryIDs...)
		input.Topic.MainCategoryId = categoryIDs[0]
		if input.Create {
			input.Topic.PostCount = 1
			input.Topic.PostSeq = 1
			if err := tx.Create(input.Topic).Error; err != nil {
				return err
			}
			input.FirstPost.TopicId = input.Topic.Id
			input.FirstPost.PostNo = 1
			if err := tx.Create(input.FirstPost).Error; err != nil {
				return err
			}
			input.Topic.FirstPostId = input.FirstPost.Id
			input.Topic.LastPostId = input.FirstPost.Id
			now := time.Now()
			input.Topic.LastPostedAt = &now
			if err := topics.SaveWithDB(tx, input.Topic); err != nil {
				return err
			}
		} else {
			if input.Topic.Id == 0 || input.FirstPost.Id == 0 || input.FirstPost.TopicId != input.Topic.Id {
				return errors.New("existing topic and first post are inconsistent")
			}
			if err := topics.SaveWithDB(tx, input.Topic); err != nil {
				return err
			}
			if err := tx.Save(input.FirstPost).Error; err != nil {
				return err
			}
		}
		if err := attachments.BindWithDB(tx, input.FirstPost.UserId, input.FirstPost.Id, input.FirstPost.Attachments); err != nil {
			return err
		}
		if input.ReviewOnly {
			return nil
		}
		return topicCategoryIndex.ReplaceTopicCategoriesWithDB(tx, input.Topic.Id, categoryIDs)
	}); err != nil {
		return err
	}
	if !input.Create && !input.ReviewOnly {
		posts.RecordRevisionBestEffort(conn, previousPost, *input.FirstPost)
	}
	topicrank.Notify(input.Topic.Id)
	adjustCategoryTopicCounts(conn, oldPublished, oldCategoryIDs, isCountedTopic(input.Topic), categoryIDs)
	return nil
}

func SaveTopicCategories(topic *topics.Entity, categoryIDs []uint64) error {
	return saveTopicCategoriesWithDB(dbconnect.Connect(), topic, categoryIDs)
}

func saveTopicCategoriesWithDB(conn *gorm.DB, topic *topics.Entity, categoryIDs []uint64) error {
	if topic == nil || topic.Id == 0 {
		return errors.New("existing topic and categories are required")
	}
	categoryIDs, err := topicCategoryIndex.CanonicalTopicCategoryIDs(categoryIDs)
	if err != nil {
		return err
	}
	oldPublished := false
	oldCategoryIDs := []uint64{}
	if err := conn.Transaction(func(tx *gorm.DB) error {
		var stored topics.Entity
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "main_category_id", "status", "process_status").
			First(&stored, topic.Id).Error; err != nil {
			return err
		}
		oldPublished = isCountedTopic(&stored)
		var err error
		oldCategoryIDs, err = topicCategoryIndex.ActiveCategoryIDsByTopicWithDB(tx, topic.Id)
		if err != nil {
			return err
		}
		if err := categoryGroupPermissions.ValidateRestrictedCategorySelectionWithDB(tx, categoryIDs); err != nil {
			return err
		}
		if stored.MainCategoryId != categoryIDs[0] {
			if err := topictimers.Cancel(tx, topic.Id); err != nil {
				return err
			}
		}
		topic.CategoryIds = append([]uint64(nil), categoryIDs...)
		topic.MainCategoryId = categoryIDs[0]
		topic.Status, topic.ProcessStatus = stored.Status, stored.ProcessStatus
		if err := tx.Model(&topics.Entity{}).Where("id = ?", topic.Id).Omit("updated_at").Select("category_id", "main_category_id").Updates(topic).Error; err != nil {
			return err
		}
		return topicCategoryIndex.ReplaceTopicCategoriesWithDB(tx, topic.Id, categoryIDs)
	}); err != nil {
		return err
	}
	adjustCategoryTopicCounts(conn, oldPublished, oldCategoryIDs, isCountedTopic(topic), categoryIDs)
	return nil
}

func UpdateTopicStatus(topic *topics.Entity, nextStatus int8) error {
	return updateTopicStatusWithDB(dbconnect.Connect(), topic, nextStatus)
}

func updateTopicStatusWithDB(conn *gorm.DB, topic *topics.Entity, nextStatus int8) error {
	if topic == nil || topic.Id == 0 {
		return errors.New("existing topic is required")
	}
	previousStatus := topic.Status
	if previousStatus == nextStatus {
		return nil
	}
	wasCounted := isCountedTopic(topic)
	result := conn.Table("topics").
		Where("id = ? AND status = ? AND deleted_at IS NULL", topic.Id, previousStatus).
		Updates(map[string]any{
			"status":       nextStatus,
			"updated_at":   time.Now(),
			"published_at": gorm.Expr("CASE WHEN published_at IS NULL AND ? = 1 THEN ? ELSE published_at END", nextStatus, time.Now()),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return refreshConcurrentTopicStatus(conn, topic, nextStatus, false)
	}
	topicrank.Notify(topic.Id)
	topic.Status = nextStatus
	adjustCategoryTopicCounts(conn, wasCounted, topic.CategoryIds, isCountedTopic(topic), topic.CategoryIds)
	return nil
}

func UpdateTopicProcessStatus(topic *topics.Entity, nextStatus int8) error {
	return updateTopicProcessStatusWithDB(dbconnect.Connect(), topic, nextStatus)
}

func updateTopicProcessStatusWithDB(conn *gorm.DB, topic *topics.Entity, nextStatus int8) error {
	if topic == nil || topic.Id == 0 {
		return errors.New("existing topic is required")
	}
	previousStatus := topic.ProcessStatus
	if previousStatus == nextStatus {
		return nil
	}
	wasCounted := isCountedTopic(topic)
	result := conn.Table("topics").
		Where("id = ? AND process_status = ? AND deleted_at IS NULL", topic.Id, previousStatus).
		UpdateColumns(map[string]any{
			"process_status": nextStatus,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return refreshConcurrentTopicStatus(conn, topic, nextStatus, true)
	}
	topicrank.Notify(topic.Id)
	topic.ProcessStatus = nextStatus
	adjustCategoryTopicCounts(conn, wasCounted, topic.CategoryIds, isCountedTopic(topic), topic.CategoryIds)
	return nil
}

func refreshConcurrentTopicStatus(conn *gorm.DB, topic *topics.Entity, expected int8, processStatus bool) error {
	var stored topics.Entity
	if err := conn.Select("id", "status", "process_status").First(&stored, topic.Id).Error; err != nil {
		return err
	}
	if processStatus {
		topic.ProcessStatus = stored.ProcessStatus
		if stored.ProcessStatus != expected {
			return errors.New("topic moderation status changed concurrently")
		}
		return nil
	}
	topic.Status = stored.Status
	if stored.Status != expected {
		return errors.New("topic publication status changed concurrently")
	}
	return nil
}

func DeleteTopic(topic *topics.Entity) error {
	return deleteTopicWithDB(dbconnect.Connect(), topic)
}

func deleteTopicWithDB(conn *gorm.DB, topic *topics.Entity) error {
	if topic == nil || topic.Id == 0 {
		return errors.New("existing topic is required")
	}
	var counted bool
	var categoryIDs []uint64
	if err := conn.Transaction(func(tx *gorm.DB) error {
		stored, err := solutions.LockTopic(tx, topic.Id)
		if err != nil {
			return err
		}
		counted = isCountedTopic(&stored)
		categoryIDs, err = topicCategoryIndex.ActiveCategoryIDsByTopicWithDB(tx, topic.Id)
		if err != nil {
			return err
		}
		if _, err = topicCategoryIndex.DeleteByTopicIdWithDB(tx, topic.Id); err != nil {
			return err
		}
		if err := solutions.Remove(tx, topic.Id); err != nil {
			return err
		}
		return tx.Delete(topic).Error
	}); err != nil {
		return err
	}
	adjustCategoryTopicCounts(conn, counted, categoryIDs, false, nil)
	return nil
}

func isCountedTopic(topic *topics.Entity) bool {
	return topic != nil && topic.IsPublished() && !topic.DeletedAt.Valid
}

func adjustCategoryTopicCounts(conn *gorm.DB, oldCounted bool, oldIDs []uint64, newCounted bool, newIDs []uint64) {
	oldSet := make(map[uint64]struct{}, len(oldIDs))
	newSet := make(map[uint64]struct{}, len(newIDs))
	if oldCounted {
		for _, id := range oldIDs {
			if id > 0 {
				oldSet[id] = struct{}{}
			}
		}
	}
	if newCounted {
		for _, id := range newIDs {
			if id > 0 {
				newSet[id] = struct{}{}
			}
		}
	}
	incrementIDs := make([]uint64, 0, len(newSet))
	decrementIDs := make([]uint64, 0, len(oldSet))
	for id := range newSet {
		if _, existed := oldSet[id]; !existed {
			incrementIDs = append(incrementIDs, id)
		}
	}
	for id := range oldSet {
		if _, remains := newSet[id]; !remains {
			decrementIDs = append(decrementIDs, id)
		}
	}
	// Display counts must not turn an already committed write into a client error.
	if err := category.AdjustTopicCountsWithDB(conn, incrementIDs, decrementIDs); err != nil {
		slog.Error("adjust category topic counts", "increment", incrementIDs, "decrement", decrementIDs, "err", err)
	}
}
