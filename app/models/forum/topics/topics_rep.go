package topics

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/bundles/pageutil"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/topicrank"
	"gorm.io/gorm"
)

func SaveOrCreateById(entity *Entity) int64 {
	var result *gorm.DB
	if entity.Id == 0 {
		result = builder().Create(entity)
	} else {
		result = builder().Save(entity)
	}
	if result.Error == nil {
		if entity.Status == 1 && entity.PublishedAt == nil {
			now := time.Now()
			if err := SetPublishedAt(context.Background(), entity.Id, now); err != nil {
				return 0
			}
			entity.PublishedAt = &now
		}
		topicrank.Notify(entity.Id)
	}
	return result.RowsAffected
}
func Create(entity *Entity) error {
	if err := builder().Create(entity).Error; err != nil {
		return err
	}
	if entity.Status == 1 && entity.PublishedAt == nil {
		now := time.Now()
		if err := SetPublishedAt(context.Background(), entity.Id, now); err != nil {
			return err
		}
		entity.PublishedAt = &now
	}
	topicrank.Notify(entity.Id)
	return nil
}
func Delete(entity *Entity) int64 { return builder().Delete(entity).RowsAffected }
func Save(entity *Entity) error {
	if err := SaveWithDB(builder(), entity); err != nil {
		return err
	}
	topicrank.Notify(entity.Id)
	return nil
}

// SaveWithDB leaves event publication to the caller after its transaction commits.
func SaveWithDB(db *gorm.DB, entity *Entity) error {
	if err := db.Save(entity).Error; err != nil {
		return err
	}
	if entity.Status == 1 && entity.PublishedAt == nil {
		now := time.Now()
		result := db.Table(tableName).Where(queryopt.Eq("id", entity.Id)).Where(queryopt.IsNull("published_at")).UpdateColumn("published_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			entity.PublishedAt = &now
		}
	}
	return nil
}
func SaveNoUpdate(entity *Entity) error {
	if err := SaveWithDB(builder().Omit("updated_at"), entity); err != nil {
		return err
	}
	topicrank.Notify(entity.Id)
	return nil
}

func Get(id uint64) (entity Entity) {
	builder().First(&entity, id)
	return
}

func GetForAdmin(id uint64) (entity Entity) {
	builder().Unscoped().First(&entity, id)
	return
}

func GetSimple(id any) (entity Entity) {
	builder().Where(queryopt.Eq("id", id)).First(&entity)
	return
}

// GetInteractionTarget loads only the fields needed by like, bookmark and watch actions.
func GetInteractionTarget(id any) (target InteractionTarget) {
	builder().Model(&Entity{}).Where(queryopt.Eq("id", id)).First(&target)
	return
}

func GetMaxId() uint64 {
	var entity Entity
	builder().Order(queryopt.Desc("id")).Limit(1).First(&entity)
	return entity.Id
}

func QueryById(startId uint64, limit int) (entities []*Entity) {
	builder().Where(queryopt.Gt("id", startId)).Limit(limit).Order(queryopt.Asc("id")).Find(&entities)
	return
}

func GetMapByIds(ids []uint64) map[uint64]Entity {
	var list []Entity
	if len(ids) == 0 {
		return map[uint64]Entity{}
	}
	builder().Where("id in ?", ids).Find(&list)
	result := make(map[uint64]Entity, len(list))
	for _, item := range list {
		result[item.Id] = item
	}
	return result
}

func GetPointerMapByIds(ids []uint64) map[uint64]*Entity {
	if len(ids) == 0 {
		return map[uint64]*Entity{}
	}
	var list []*Entity
	builder().Where("id in ?", ids).Find(&list)
	result := make(map[uint64]*Entity, len(list))
	for _, item := range list {
		if item != nil {
			result[item.Id] = item
		}
	}
	return result
}

func GetLatestPublished(limit int) (entities []*Entity, err error) {
	return GetLatestPublishedForAudience(limit, nil, false)
}

func GetLatestPublishedForAudience(limit int, readableCategoryIDs []uint64, filterAudience bool) (entities []*Entity, err error) {
	if filterAudience && len(readableCategoryIDs) == 0 {
		return []*Entity{}, nil
	}
	query := builder().
		Where(queryopt.Eq("status", 1)).
		Where(queryopt.Eq("process_status", 0))
	query = applyAudienceFilter(query, readableCategoryIDs, filterAudience)
	err = query.
		Order(queryopt.Desc("updated_at")).
		Order(queryopt.Desc("id")).
		Limit(limit).
		Find(&entities).Error
	return
}

func applyAudienceFilter(query *gorm.DB, readableCategoryIDs []uint64, filterAudience bool) *gorm.DB {
	if !filterAudience {
		return query
	}
	return query.Where("topics.main_category_id IN ?", readableCategoryIDs)
}

func GetLatestPublishedByUserId(userId uint64, limit int) ([]*Entity, error) {
	return GetLatestPublishedByUserIdForAudience(userId, limit, nil, false)
}

func GetLatestPublishedByUserIdForAudience(userId uint64, limit int, readableCategoryIDs []uint64, filterAudience bool) ([]*Entity, error) {
	if filterAudience && len(readableCategoryIDs) == 0 {
		return []*Entity{}, nil
	}
	var entities []*Entity
	query := builder().
		Where(queryopt.Eq("user_id", userId)).
		Where(queryopt.Eq("status", 1)).
		Where(queryopt.Eq("process_status", 0))
	query = applyAudienceFilter(query, readableCategoryIDs, filterAudience)
	err := query.
		Order(queryopt.Desc("updated_at")).
		Order(queryopt.Desc("id")).
		Limit(limit).
		Find(&entities).Error
	return entities, err
}

func GetPublishedByUserBeforeId(userId uint64, beforeId uint64, limit int) ([]*Entity, error) {
	return GetPublishedByUserBeforeIdForAudience(userId, beforeId, limit, nil, false)
}

func GetPublishedByUserBeforeIdForAudience(userId uint64, beforeId uint64, limit int, readableCategoryIDs []uint64, filterAudience bool) ([]*Entity, error) {
	if filterAudience && len(readableCategoryIDs) == 0 {
		return []*Entity{}, nil
	}
	var entities []*Entity
	query := builder().
		Where(queryopt.Eq("user_id", userId)).
		Where(queryopt.Eq("status", 1)).
		Where(queryopt.Eq("process_status", 0))
	if beforeId > 0 {
		query = query.Where(queryopt.Lt("id", beforeId))
	}
	query = applyAudienceFilter(query, readableCategoryIDs, filterAudience)
	err := query.Order(queryopt.Desc("id")).Limit(limit).Find(&entities).Error
	return entities, err
}

func GetDraftsByUserId(userId uint64, limit int) ([]*Entity, error) {
	var entities []*Entity
	err := builder().
		Where(queryopt.Eq("user_id", userId)).
		Where(queryopt.Eq("status", 0)).
		Order(queryopt.Desc("updated_at")).
		Order(queryopt.Desc("id")).
		Limit(limit).
		Find(&entities).Error
	return entities, err
}

func CantWriteNew(userId uint64, maxCount int64) bool {
	count, err := DailyCreatedCount(userId)
	return err != nil || count >= maxCount
}

func DailyCreatedCount(userId uint64) (int64, error) {
	var count int64
	err := builder().Where(queryopt.Eq("user_id", userId)).Where(queryopt.Gt("created_at", time.Now().Format("2006-01-02"))).Count(&count).Error
	return count, err
}

type PageQuery struct {
	QuestionFilter      string
	Page, PageSize      int
	Search              string
	UserId              uint64
	FilterStatus        bool
	CategoryId          uint64
	FilterAudience      bool
	ReadableCategoryIds []uint64
	SparseAudience      bool // Plan hint only. Never used to decide visibility.
	Sort                string
}

type AdminPageQuery struct {
	ModerationStatus string
	CategoryId       uint64
	Page, PageSize   int
	Search           string
	UserId           uint64
}

type ModerationPageQuery struct {
	Page, PageSize      int
	FilterProcessStatus bool
	ProcessStatus       int8
	CategoryIDs         []uint64
}

type TopicPage struct {
	Page     int
	PageSize int
	HasNext  bool
	Data     []Entity
}

func Page(q PageQuery) (TopicPage, error) {
	return PageWithDB(dbconnect.Connect(), q)
}

// ListPage projects the fields consumed by the public list transformer.
// Keep Page and PageWithDB returning complete entities for other callers.
func ListPage(q PageQuery) (TopicPage, error) {
	const fields = "topics.id, topics.title, topics.category_id, topics.main_category_id, topics.user_id, " +
		"topics.process_status, topics.discussion_state, topics.view_count, topics.reply_count, " +
		"topics.last_post_id, topics.last_posted_at, topics.pin_weight, topics.excerpt, " +
		"topics.first_image_url, topics.posters, topics.created_at, topics.updated_at"
	return pageWithColumns(dbconnect.Connect(), q, fields)
}

func PageWithDB(conn *gorm.DB, q PageQuery) (TopicPage, error) {
	return pageWithColumns(conn, q, "topics.*")
}

func pageWithColumns(conn *gorm.DB, q PageQuery, columns string) (TopicPage, error) {
	var list []Entity
	q.Page = max(q.Page-1, 0)
	q.PageSize = pageutil.BoundPageSize(q.PageSize)
	queryLimit := q.PageSize + 1
	if conn == nil {
		return TopicPage{}, gorm.ErrInvalidDB
	}
	if q.FilterAudience && len(q.ReadableCategoryIds) == 0 {
		return TopicPage{Page: q.Page + 1, PageSize: q.PageSize, Data: []Entity{}}, nil
	}
	b := conn.Table(tableName).Select(columns)
	const questionCategories = "(SELECT id FROM category WHERE category_type = ?)"
	switch q.QuestionFilter {
	case "discussion":
		b = b.Where("topics.main_category_id NOT IN "+questionCategories, category.Question)
	case "question", "solved", "unsolved":
		b = b.Where("topics.main_category_id IN "+questionCategories, category.Question)
		const exists = "EXISTS (SELECT 1 FROM topic_solutions s WHERE s.topic_id = topics.id)"
		if q.QuestionFilter == "solved" {
			b = b.Where(exists)
		} else if q.QuestionFilter == "unsolved" {
			b = b.Where("NOT " + exists)
		}
	}
	sqlite := conn.Dialector.Name() == "sqlite"
	sparseAudience := sqlite && q.FilterAudience && q.SparseAudience
	sortIDs := false
	if sparseAudience {
		// Materialize matching primary keys from the main-category index.
		// NOT INDEXED prevents scanning the global sort index for rare matches.
		b = b.Table("topics AS topics NOT INDEXED").
			Where("topics.id IN (SELECT id FROM topics WHERE main_category_id IN ?)", q.ReadableCategoryIds)
	}
	if q.CategoryId != 0 {
		if sqlite && !sparseAudience {
			plan, err := sqliteCategoryPlan(conn, q.CategoryId, q.Sort)
			if err != nil {
				return TopicPage{}, err
			}
			if plan != globalOrder {
				b = b.Table("topics AS topics NOT INDEXED")
				sortIDs = plan == categoryIDs
			}
		}
		b = b.Joins(
			`JOIN topic_category_index category_idx ON category_idx.topic_id = topics.id AND category_idx.category_id = ? AND category_idx.effective = ?`,
			q.CategoryId, 1,
		)
	}
	b = applyTopicPageFilters(b, q)
	if q.FilterAudience && !sparseAudience {
		b = applyAudienceFilter(b, q.ReadableCategoryIds, true)
	}
	b = b.Order(pageOrder(q.Sort))
	b = b.Limit(queryLimit).Offset(q.PageSize * q.Page)
	// On deep default pages the SQLite list index covers visibility and
	// ordering. Skip IDs in that index before reading the requested rows.
	deepPage := sqlite && q.Page >= 32 && q.CategoryId == 0 && !sparseAudience &&
		q.FilterStatus && (q.Sort == "" || q.Sort == "latest") && q.UserId == 0 && q.Search == ""
	if sortIDs || deepPage {
		// Keep large text fields out of the temporary sort. Fetch the selected
		// page by primary key and restore its deterministic order.
		ids := b.Model(&Entity{}).Select("topics.id")
		b = conn.Table("topics AS topics NOT INDEXED").Select(columns).Where("topics.id IN (?)", ids).Order(pageOrder(q.Sort))
	}
	if err := b.Find(&list).Error; err != nil {
		return TopicPage{}, err
	}
	list, hasNext := pageutil.TrimPage(list, q.PageSize)
	return TopicPage{Page: q.Page + 1, PageSize: q.PageSize, Data: list, HasNext: hasNext}, nil
}

type categoryPlan uint8

const (
	globalOrder categoryPlan = iota
	categoryRows
	categoryIDs
)

// Sample the 257th newest membership. If IDs look old, check the actual
// sort order too: older topics can still dominate by activity or views.
// Skip the ranking probe for small sets. For larger sets sample
// beyond the first page so a few pinned rows cannot force a global scan.
// These estimates only select a plan. The page query enforces all filters.
func sqliteCategoryPlan(conn *gorm.DB, categoryID uint64, sort string) (categoryPlan, error) {
	probe := `SELECT CASE WHEN topic_id > coalesce((SELECT max(id) FROM topics), 0) - 32768
        THEN 1
        WHEN NOT EXISTS (
            SELECT 1 FROM topic_category_index WHERE effective = 1 AND category_id = ?
            LIMIT 1 OFFSET 4096
        ) THEN 0
        ELSE EXISTS (
            SELECT 1 FROM (
                SELECT topics.id FROM topics WHERE status = 1 AND process_status = 0
                ORDER BY ` + pageOrder(sort) + ` LIMIT 1024 OFFSET 20
            ) ranked CROSS JOIN topic_category_index m
            WHERE m.topic_id = ranked.id AND m.effective = 1 AND m.category_id = ?
            LIMIT 1 OFFSET 2
        ) END
        FROM topic_category_index WHERE effective = 1 AND category_id = ?
        ORDER BY topic_id DESC LIMIT 1 OFFSET 256`
	var recent bool
	err := conn.Raw(probe, categoryID, categoryID, categoryID).Row().Scan(&recent)
	if errors.Is(err, sql.ErrNoRows) {
		return categoryRows, nil
	}
	if err != nil || recent {
		return globalOrder, err
	}
	return categoryIDs, nil
}

func applyTopicPageFilters(query *gorm.DB, q PageQuery) *gorm.DB {
	if q.Search != "" {
		query = query.Where(queryopt.Like("topics.title", q.Search))
	}
	if q.UserId != 0 {
		query = query.Where(queryopt.Eq("topics.user_id", q.UserId))
	}
	if q.FilterStatus {
		query = query.Where(queryopt.Eq("topics.status", 1))
		query = query.Where(queryopt.Eq("topics.process_status", 0))
	}
	return query
}

func PageForAdmin(q AdminPageQuery) struct {
	Page     int
	PageSize int
	HasNext  bool
	Data     []Entity
} {
	var list []Entity
	q.Page = max(q.Page-1, 0)
	q.PageSize = pageutil.BoundPageSize(q.PageSize)
	queryLimit := q.PageSize + 1
	b := builder().Unscoped()
	if q.Search != "" {
		b.Where(queryopt.Like("title", q.Search))
	}
	if q.UserId != 0 {
		b.Where(queryopt.Eq("user_id", q.UserId))
	}
	if q.ModerationStatus == "rejected" {
		b = b.Where("moderation_status IN ?", []string{"rejected", "denied"})
	} else if q.ModerationStatus != "" {
		b = b.Where("moderation_status = ?", q.ModerationStatus)
	}
	if q.CategoryId != 0 {
		b = b.Where("id IN (SELECT topic_id FROM topic_category_index WHERE category_id = ? AND effective = 1)", q.CategoryId)
	}
	if q.ModerationStatus == "pending" || q.ModerationStatus == "rejected" {
		b = b.Order("updated_at ASC").Order("id ASC")
	} else {
		b = b.Order("pin_weight DESC").Order("updated_at DESC").Order("id DESC")
	}
	b.Limit(queryLimit).Offset(q.PageSize * q.Page).Find(&list)
	list, hasNext := pageutil.TrimPage(list, q.PageSize)
	return struct {
		Page     int
		PageSize int
		HasNext  bool
		Data     []Entity
	}{Page: q.Page + 1, PageSize: q.PageSize, Data: list, HasNext: hasNext}
}

func PageForModeration(q ModerationPageQuery) struct {
	Page     int
	PageSize int
	Total    int64
	HasNext  bool
	Data     []Entity
} {
	var list []Entity
	q.Page = max(q.Page-1, 0)
	q.PageSize = pageutil.BoundPageSize(q.PageSize)
	queryLimit := q.PageSize + 1
	b := builder().Where(queryopt.Eq("status", 1))
	if q.FilterProcessStatus {
		b.Where(queryopt.Eq("process_status", q.ProcessStatus))
	}
	if len(q.CategoryIDs) > 0 {
		b.Where(
			`EXISTS (SELECT 1 FROM topic_category_index idx WHERE idx.topic_id = topics.id AND idx.category_id IN (?) AND idx.effective = ?)`,
			q.CategoryIDs,
			1,
		)
	}
	b.Limit(queryLimit).Offset(q.PageSize * q.Page).Order(queryopt.Desc("updated_at")).Order(queryopt.Desc("id")).Find(&list)
	list, hasNext := pageutil.TrimPage(list, q.PageSize)
	total := int64(q.Page*q.PageSize + len(list))
	if hasNext {
		total++
	}
	return struct {
		Page     int
		PageSize int
		Total    int64
		HasNext  bool
		Data     []Entity
	}{Page: q.Page + 1, PageSize: q.PageSize, Data: list, Total: total, HasNext: hasNext}
}

func UpdateProcessStatus(id uint64, processStatus int8) error {
	result := builder().Where(queryopt.Eq("id", id)).Update("process_status", processStatus)
	if result.Error == nil && result.RowsAffected > 0 {
		topicrank.Notify(id)
	}
	return result.Error
}

func UpdatePinWeight(id uint64, pinWeight int) error {
	return builder().Where(queryopt.Eq("id", id)).Updates(map[string]any{
		"pin_weight": pinWeight,
	}).Error
}

func IncrementLike(topicID uint64) int64 {
	result := builder().Exec("UPDATE topics SET like_count = like_count + 1 WHERE id = ?", topicID)
	if result.Error == nil && result.RowsAffected > 0 {
		topicrank.Notify(topicID)
	}
	return result.RowsAffected
}

func DecrementLike(topicID uint64) int64 {
	result := builder().Exec("UPDATE topics SET like_count = like_count - 1 WHERE id = ?", topicID)
	if result.Error == nil && result.RowsAffected > 0 {
		topicrank.Notify(topicID)
	}
	return result.RowsAffected
}

func IncrementViews(counts map[uint64]uint64) error {
	// Group identical deltas so each statement remains an atomic increment.
	// Bound the number of parameters and locks held by a single statement.
	groups := make(map[uint64][]uint64)
	for id, count := range counts {
		if id != 0 && count != 0 {
			if len(counts) == 1 {
				return builder().Exec("UPDATE topics SET view_count = view_count + ? WHERE id = ?", count, id).Error
			}
			groups[count] = append(groups[count], id)
		}
	}
	for count, ids := range groups {
		for batch := range slices.Chunk(ids, 256) {
			if err := builder().Exec("UPDATE topics SET view_count = view_count + ? WHERE id IN ?", count, batch).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func IncrementPostFast(topicId uint64, posters []Poster, lastPostID uint64, lastPostedAt time.Time) error {
	return IncrementPostFastWithDB(builder(), topicId, posters, lastPostID, lastPostedAt)
}

func IncrementPostFastWithDB(db *gorm.DB, topicId uint64, posters []Poster, lastPostID uint64, lastPostedAt time.Time) error {
	return db.Model(&Entity{}).Where("id = ?", topicId).Updates(map[string]any{
		"post_count":  gorm.Expr("post_count + 1"),
		"reply_count": gorm.Expr("reply_count + 1"),
		"posters":     jsonopt.Encode(posters),
		"last_post_id": gorm.Expr(
			"CASE WHEN last_posted_at IS NULL OR last_posted_at < ? OR (last_posted_at = ? AND last_post_id < ?) THEN ? ELSE last_post_id END",
			lastPostedAt, lastPostedAt, lastPostID, lastPostID,
		),
		"last_posted_at": gorm.Expr(
			"CASE WHEN last_posted_at IS NULL OR last_posted_at < ? THEN ? ELSE last_posted_at END",
			lastPostedAt, lastPostedAt,
		),
		"updated_at": time.Now(),
	}).Error
}

func DecrementPostFast(topicId uint64, posters []Poster, lastPostID uint64, lastPostedAt time.Time) error {
	return builder().Where("id = ?", topicId).Updates(map[string]any{
		"post_count":     gorm.Expr("CASE WHEN post_count > 0 THEN post_count - 1 ELSE 0 END"),
		"reply_count":    gorm.Expr("CASE WHEN reply_count > 0 THEN reply_count - 1 ELSE 0 END"),
		"posters":        jsonopt.Encode(posters),
		"last_post_id":   lastPostID,
		"last_posted_at": lastPostedAt,
	}).Error
}

var ErrDiscussionClosed = errors.New("discussion closed")

func GetDiscussionTopic(id uint64) (Entity, error) {
	var topic Entity
	err := builder().First(&topic, id).Error
	return topic, err
}

// Use the table directly: discussion_state is read-only on ordinary Entity saves.
func ChangeDiscussionWithDB(tx *gorm.DB, topic Entity, next DiscussionState) (bool, error) {
	r := tx.Table(tableName).
		Where("id = ? AND deleted_at IS NULL AND status = 1 AND process_status = 0", topic.Id).
		Where("main_category_id = ? AND user_id = ? AND discussion_state = ?", topic.MainCategoryId, topic.UserId, topic.DiscussionState).
		UpdateColumn("discussion_state", next)
	return r.RowsAffected == 1, r.Error
}

func ReservePostSequence(topicId uint64) (uint64, error) {
	return ReservePostSequenceWithDB(builder(), topicId)
}

func ReservePostSequenceWithDB(db *gorm.DB, topicId uint64) (uint64, error) {
	result := db.Model(&Entity{}).
		Where("id = ? AND discussion_state = ?", topicId, DiscussionOpen).
		Update("post_seq", gorm.Expr("post_seq + 1"))
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected == 0 {
		// The UPDATE saw a closed or missing topic. A later reopen must
		// not turn the failed reservation into a not-found response.
		var target struct{ Id uint64 }
		if err := db.Model(&Entity{}).Where("id = ?", topicId).Take(&target).Error; err != nil {
			return 0, err
		}
		return 0, ErrDiscussionClosed
	}

	var postSeq uint64
	err := db.Model(&Entity{}).
		Select("post_seq").
		Where("id = ?", topicId).
		Scan(&postSeq).Error
	return postSeq, err
}

// Only fixed SQL fragments are returned, including for unrecognized input.
func pageOrder(sort string) string {
	switch sort {
	case "hot":
		return "topics.rank_score desc,topics.id desc"
	case "popular":
		return "topics.view_count desc,topics.id desc"
	case "new":
		return "topics.created_at desc,topics.id desc"
	default:
		return "topics.pin_weight desc,topics.updated_at desc,topics.id desc"
	}
}
