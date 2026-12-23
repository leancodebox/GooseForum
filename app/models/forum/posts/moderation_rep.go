package posts

import (
	"time"
)

type ReviewRow struct {
	CreatedAt         time.Time `json:"createdAt"`
	Id                uint64    `json:"id"`
	TopicId           uint64    `json:"topicId"`
	TopicTitle        string    `json:"topicTitle"`
	UserId            uint64    `json:"userId"`
	PostNo            uint64    `json:"postNo"`
	Content           string    `json:"content"`
	ModerationStatus  string    `json:"moderationStatus"`
	ModerationReason  string    `json:"moderationReason"`
	ModerationVersion uint64    `json:"moderationVersion"`
	ProcessStatus     int8      `json:"processStatus"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

func ListForReview(status, search string, page, size int) ([]ReviewRow, error) {
	var rows []ReviewRow
	q := builder().Model(&Entity{}).
		Select("posts.id, posts.topic_id, topics.title AS topic_title, posts.user_id, posts.post_no, posts.content, posts.moderation_status, posts.moderation_reason, posts.moderation_version, posts.process_status, posts.created_at, posts.updated_at").
		Joins("JOIN topics ON topics.id = posts.topic_id AND topics.deleted_at IS NULL").Where("posts.post_no > 1")
	if status == "rejected" {
		q = q.Where("posts.moderation_status IN ?", []string{"rejected", "denied"})
	} else if status != "" {
		q = q.Where("posts.moderation_status = ?", status)
	}
	if search != "" {
		q = q.Where("topics.title LIKE ?", "%"+search+"%")
	}
	err := q.Order("posts.updated_at ASC").Order("posts.id ASC").Offset((page - 1) * size).Limit(size + 1).Scan(&rows).Error
	return rows, err
}
