package posts

import (
	"context"
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicrank"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SaveOrCreateById(entity *Entity) int64 {
	if entity.Id == 0 {
		return builder().Create(entity).RowsAffected
	}

	return builder().Save(entity).RowsAffected
}

// SaveLinkPreviewsWithDB leaves the author's edit time and newer versions alone.
func SaveLinkPreviewsWithDB(db *gorm.DB, id, version uint64, previews []LinkPreview) error {
	_, err := storeLinkPreviews(db, id, version, previews)
	return err
}

func StoreLinkPreviews(id, version uint64, previews []LinkPreview) (bool, error) {
	return storeLinkPreviews(builder(), id, version, previews)
}

func storeLinkPreviews(db *gorm.DB, id, version uint64, previews []LinkPreview) (bool, error) {
	result := db.Model(&Entity{}).Where("id = ? AND moderation_version = ?", id, version).
		Select("link_previews").UpdateColumns(&Entity{LinkPreviews: previews})
	return result.RowsAffected > 0, result.Error
}

func SaveNoUpdate(entity *Entity) error {
	return builder().Where("id = ? AND moderation_version = ?", entity.Id, entity.ModerationVersion).
		UpdateColumns(map[string]any{"rendered_html": entity.RenderedHTML, "rendered_version": entity.RenderedVersion}).Error
}

func Create(entity *Entity) error {
	if err := CreateWithDB(builder(), entity); err != nil {
		return err
	}
	topicrank.Notify(entity.TopicId)
	return nil
}

// CreateWithDB leaves event publication to the transaction owner.
func CreateWithDB(db *gorm.DB, entity *Entity) error { return db.Create(entity).Error }

func Save(entity *Entity) error {
	db := builder()
	if err := db.Save(entity).Error; err != nil {
		return err
	}
	topicrank.Notify(entity.TopicId)
	return nil
}

func Get(id uint64) (entity Entity) {
	builder().First(&entity, id)
	return
}

var ErrVersionConflict = errors.New("content changed; reload before reviewing")

// SaveReviewed compares the version before changing content or an admin decision.
func SaveReviewed(entity *Entity, version uint64) error {
	return SaveReviewedWithDB(builder(), entity, version)
}

// SaveReviewedWithDB is the transaction-injectable form used by isolated
// tests and callers that already own the database connection.
func SaveReviewedWithDB(db *gorm.DB, entity *Entity, version uint64) error {
	return saveReviewedWithDB(db, entity, version, false)
}

// SaveReviewedWithRevision records the previous source content when a user
// edit changes it. Moderation-only callers keep using SaveReviewed so review
// decisions do not create misleading edit history.
func SaveReviewedWithRevision(entity *Entity, version uint64) error {
	return SaveReviewedWithRevisionWithDB(dbconnect.Connect(), entity, version)
}

func SaveReviewedWithRevisionWithDB(db *gorm.DB, entity *Entity, version uint64) error {
	return saveReviewedWithDB(db, entity, version, true)
}

func saveReviewedWithDB(db *gorm.DB, entity *Entity, version uint64, recordRevision bool) error {
	// A single conditional update needs no cross-step transaction. Attachment
	// claims still require atomicity with the post that references them.
	var previous Entity
	write := func(conn *gorm.DB) error {
		if recordRevision {
			if err := conn.First(&previous, entity.Id).Error; err != nil {
				return err
			}
			if previous.ModerationVersion != version {
				return ErrVersionConflict
			}
		}
		update := conn.Model(&Entity{}).Where("id = ? AND moderation_version = ?", entity.Id, version)
		if recordRevision {
			// Synchronize the edit statement with closing the topic. SQLite already
			// serializes writers; MySQL and PostgreSQL lock the matching topic row.
			openTopic := conn.Model(&topics.Entity{}).Select("id").
				Where("id = ? AND discussion_state = ?", previous.TopicId, topics.DiscussionOpen).
				Clauses(clause.Locking{Strength: "SHARE"})
			update = update.Where("topic_id IN (?)", openTopic)
		}
		result := update.
			Select("attachments", "content", "source_version", "legacy_mention_ids", "rendered_html", "rendered_version", "link_previews", "process_status", "moderation_status", "moderation_reason", "moderation_version", "moderated_at", "updated_at", "published_at").Updates(entity)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if recordRevision {
				var topic topics.Entity
				if err := conn.Clauses(clause.Locking{Strength: "SHARE"}).Select("discussion_state").First(&topic, previous.TopicId).Error; err != nil {
					return err
				}
				if topic.DiscussionState != topics.DiscussionOpen {
					return topics.ErrDiscussionClosed
				}
			}
			return ErrVersionConflict
		}
		return attachments.BindWithDB(conn, entity.UserId, entity.Id, entity.Attachments)
	}
	var err error
	if entity.PostNo > 1 && entity.ProcessStatus != 0 {
		err = writeHiddenReply(db, entity, write)
	} else if len(entity.Attachments) > 0 {
		err = db.Transaction(write)
	} else {
		err = write(db.Session(&gorm.Session{SkipDefaultTransaction: true}))
	}
	if err != nil {
		return err
	}
	if recordRevision {
		RecordRevisionBestEffort(db, previous, *entity)
	}

	topicrank.Notify(entity.TopicId)
	return nil
}

func GetByIds(ids []uint64) []*Entity {
	rows, _ := byIDs(context.Background(), ids)
	return rows
}

func byIDs(ctx context.Context, ids []uint64) (rows []*Entity, err error) {
	if len(ids) > 0 {
		err = builder().WithContext(ctx).Where("id in ?", ids).Find(&rows).Error
	}
	return
}

func GetMapByIds(ids []uint64) map[uint64]*Entity {
	result, _ := MapByIDs(context.Background(), ids)
	return result
}

func MapByIDs(ctx context.Context, ids []uint64) (map[uint64]*Entity, error) {
	list, err := byIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[uint64]*Entity, len(list))
	for _, item := range list {
		if item != nil {
			result[item.Id] = item
		}
	}
	return result, nil
}

func UpdateProcessStatus(id uint64, processStatus int8) error {
	db := builder()
	var entity Entity
	if err := db.First(&entity, id).Error; err != nil {
		return err
	}
	write := func(tx *gorm.DB) error {
		return tx.Model(&Entity{}).Where("id = ?", id).Updates(map[string]any{"process_status": processStatus, "moderation_version": gorm.Expr("moderation_version + 1"), "moderation_status": "none"}).Error
	}
	var err error
	if processStatus != 0 && entity.PostNo > 1 {
		err = writeHiddenReply(db, &entity, write)
	} else {
		err = write(db)
	}
	if err != nil {
		return err
	}
	topicrank.Notify(entity.TopicId)
	return nil
}

// Serialize loss of visibility with accepting an answer on the same topic.
func writeHiddenReply(db *gorm.DB, post *Entity, write func(*gorm.DB) error) error {
	return db.Session(&gorm.Session{NewDB: true}).Transaction(func(tx *gorm.DB) error {
		topic, err := solutions.LockTopic(tx, post.TopicId)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return write(tx)
		}
		if err != nil {
			return err
		}
		if err := write(tx); err != nil {
			return err
		}
		return solutions.RemovePost(tx, topic.Id, post.Id)
	})
}
func DeleteEntity(entity *Entity) error {
	err := writeHiddenReply(dbconnect.Connect(), entity, func(tx *gorm.DB) error {
		r := tx.Delete(entity)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err == nil {
		topicrank.Notify(entity.TopicId)
	}
	return err
}

func GetFirstPageByTopicId(topicId uint64) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Limit(20).
		Order(queryopt.Asc("post_no")).
		Order(queryopt.Asc("id")).
		Find(&entities)
	return
}

func GetByTopicPostNoAsc(topicId uint64, limit int) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Limit(limit).
		Order(queryopt.Asc("post_no")).
		Order(queryopt.Asc("id")).
		Find(&entities)
	return
}

func GetByTopicPostNoDesc(topicId uint64, limit int) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Limit(limit).
		Order(queryopt.Desc("post_no")).
		Order(queryopt.Desc("id")).
		Find(&entities)
	reversePosts(entities)
	return
}

func GetByTopicPostNoAfter(topicId uint64, postNo uint64, limit int) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Where(queryopt.Gt("post_no", postNo)).
		Limit(limit).
		Order(queryopt.Asc("post_no")).
		Order(queryopt.Asc("id")).
		Find(&entities)
	return
}

func GetByTopicPostNoBefore(topicId uint64, postNo uint64, limit int) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Where(queryopt.Lt("post_no", postNo)).
		Limit(limit).
		Order(queryopt.Desc("post_no")).
		Order(queryopt.Desc("id")).
		Find(&entities)
	reversePosts(entities)
	return
}

func GetByTopicPostNoAtOrAfter(topicId uint64, postNo uint64) (entity Entity, ok bool) {
	err := builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Where(queryopt.Ge("post_no", postNo)).
		Order(queryopt.Asc("post_no")).
		Order(queryopt.Asc("id")).
		First(&entity).Error
	return entity, err == nil
}

func GetByTopicPostNoAtOrBefore(topicId uint64, postNo uint64) (entity Entity, ok bool) {
	err := builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Where(queryopt.Le("post_no", postNo)).
		Order(queryopt.Desc("post_no")).
		Order(queryopt.Desc("id")).
		First(&entity).Error
	return entity, err == nil
}

func GetLastByTopicID(topicID uint64) (entity Entity, ok bool) {
	err := builder().Where("process_status = 0").
		Where(queryopt.Eq("topic_id", topicID)).
		Order(queryopt.Desc("post_no")).
		Order(queryopt.Desc("id")).
		First(&entity).Error
	return entity, err == nil
}

func GetMaxPostNoByTopicId(topicId uint64) uint64 {
	var entity Entity
	err := builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Order(queryopt.Desc("post_no")).
		Order(queryopt.Desc("id")).
		Limit(1).
		First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0
	}
	return entity.PostNo
}

func GetByTopicIdAfter(topicId uint64, id uint64, limit int) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Where(queryopt.Gt("id", id)).
		Limit(limit).
		Order(queryopt.Asc("id")).
		Find(&entities)
	return
}

func GetByTopicIdBefore(topicId uint64, id uint64, limit int) (entities []*Entity) {
	builder().
		Where(queryopt.Eq("topic_id", topicId)).
		Where(queryopt.Lt("id", id)).
		Limit(limit).
		Order(queryopt.Desc("id")).
		Find(&entities)
	reversePosts(entities)
	return
}

func reversePosts(entities []*Entity) {
	for i, j := 0, len(entities)-1; i < j; i, j = i+1, j-1 {
		entities[i], entities[j] = entities[j], entities[i]
	}
}
