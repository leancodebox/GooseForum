package posts

import (
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	"gorm.io/gorm"
)

const tableName = "posts"

type LinkPreview struct {
	URLHash     string `json:"urlHash"`
	Title       string `json:"title"`
	Cover       string `json:"cover,omitempty"`
	Description string `json:"description,omitempty"`
	InlineOnly  bool   `json:"inlineOnly,omitempty"`
}

type Entity struct {
	Attachments        []attachments.Info `gorm:"type:text;serializer:json" json:"attachments"`
	AgentSource        *string            `gorm:"column:agent_source;type:varchar(64);uniqueIndex:idx_posts_agent_request,priority:1" json:"-"`
	ClientRequestID    *string            `gorm:"column:client_request_id;type:varchar(36);uniqueIndex:idx_posts_agent_request,priority:2" json:"-"`
	RequestFingerprint string             `gorm:"column:request_fingerprint;type:varchar(64);not null;default:''" json:"-"`
	PublishedAt        *time.Time         `gorm:"column:published_at" json:"-"`
	Id                 uint64             `gorm:"primaryKey;column:id;autoIncrement;not null;index:idx_posts_topic_id,priority:2;;index:idx_posts_review,priority:3" json:"id"`
	TopicId            uint64             `gorm:"column:topic_id;not null;default:0;index:idx_posts_topic_created,priority:1;uniqueIndex:idx_posts_topic_no,priority:1;index:idx_posts_topic_id,priority:1;index:idx_posts_topic_process,priority:1;" json:"topicId"`
	PostNo             uint64             `gorm:"column:post_no;not null;default:0;uniqueIndex:idx_posts_topic_no,priority:2;" json:"postNo"`
	UserId             uint64             `gorm:"column:user_id;not null;default:0;index;index:idx_posts_user_created,priority:1;" json:"userId"`
	ReplyToPostId      uint64             `gorm:"column:reply_to_post_id;not null;default:0;" json:"replyToPostId"`
	Content            string             `gorm:"column:content;type:text;" json:"content"`
	SourceVersion      uint8              `gorm:"column:source_version;not null;default:0" json:"sourceVersion"` // Markdown source grammar, independent of renderer upgrades.
	LegacyMentionIDs   []uint64           `gorm:"column:legacy_mention_ids;type:text;serializer:json" json:"-"`
	RenderedHTML       string             `gorm:"column:rendered_html;type:text;" json:"renderedHTML"`
	LinkPreviews       []LinkPreview      `gorm:"column:link_previews;type:text;serializer:json" json:"-"`
	RenderedVersion    uint32             `gorm:"column:rendered_version;not null;default:0;" json:"renderedVersion"` // Renderer revision used to invalidate cached HTML.
	ProcessStatus      int8               `gorm:"column:process_status;not null;default:0;index:idx_posts_topic_process,priority:2;" json:"processStatus"`
	ModerationStatus   string             `gorm:"column:moderation_status;type:varchar(16);not null;default:'none';index:idx_posts_review,priority:1" json:"moderationStatus"`
	ModerationVersion  uint64             `gorm:"column:moderation_version;not null;default:0" json:"-"`
	ModerationReason   string             `gorm:"column:moderation_reason;type:varchar(512);not null;default:''" json:"-"`
	ModeratedAt        *time.Time         `gorm:"column:moderated_at" json:"-"`
	CreatedAt          time.Time          `gorm:"column:created_at;autoCreateTime;<-:create;index:idx_posts_topic_created,priority:2;index:idx_posts_user_created,priority:2;" json:"createdAt"`
	UpdatedAt          time.Time          `gorm:"column:updated_at;autoUpdateTime;;index:idx_posts_review,priority:2" json:"updatedAt"`
	DeletedAt          gorm.DeletedAt     `json:"-"`
}

func (itself *Entity) TableName() string {
	return tableName
}

// Older replies predate moderation and were already published. Preserve that
// fact when they are first edited under the new schema.
func (e Entity) WasPublished() bool {
	return e.PublishedAt != nil || (e.Id != 0 && (e.ModerationVersion == 0 || e.ModerationStatus == "approved"))
}
