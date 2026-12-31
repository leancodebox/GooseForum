package topics

import (
	"time"

	"gorm.io/gorm"
)

const tableName = "topics"

type DiscussionState int8

const (
	DiscussionOpen DiscussionState = iota
	DiscussionClosedByAuthor
	DiscussionClosedByManager
)

type Entity struct {
	Id uint64 `gorm:"primaryKey;column:id;autoIncrement;not null;index:idx_topics_list_default,priority:5,sort:desc;index:idx_topics_list_rank,priority:4,sort:desc;index:idx_topics_list_popular,priority:4,sort:desc;index:idx_topics_list_new,priority:4,sort:desc;index:idx_topics_admin_list,priority:3,sort:desc;index:idx_topics_admin_user_list,priority:4,sort:desc;;index:idx_topics_review,priority:3" json:"id"`
	// Ranking fields are read-only to ordinary model saves: stale topic snapshots
	// must never overwrite worker results or the first publication timestamp.
	RankScore   int64      `gorm:"column:rank_score;type:bigint;not null;default:0;->;index:idx_topics_list_rank,priority:3,sort:desc" json:"-"`
	PublishedAt *time.Time `gorm:"column:published_at;->" json:"-"`

	Title       string   `gorm:"column:title;type:varchar(512);not null;default:'';" json:"title"`
	CategoryIds []uint64 `gorm:"column:category_id;type:varchar(255);not null;default:'[]';serializer:json" json:"categoryIds"`
	// MainCategoryId is CategoryIds[0]. It is the only category that decides who
	// may read the topic. Remaining categories are public auxiliary tags; a
	// restricted category must be the topic's only category.
	MainCategoryId    uint64          `gorm:"column:main_category_id;not null;default:0;index:idx_topics_main_category;index:idx_topics_list_default,priority:6;" json:"mainCategoryId"`
	UserId            uint64          `gorm:"column:user_id;not null;default:0;index:idx_topics_user_status,priority:1;index:idx_topics_admin_user_list,priority:1;index:idx_topics_user_created,priority:1;" json:"userId"`
	Status            int8            `gorm:"column:status;not null;default:0;index:idx_topics_user_status,priority:2;index:idx_topics_list_default,priority:1;index:idx_topics_list_rank,priority:1;index:idx_topics_list_popular,priority:1;index:idx_topics_list_new,priority:1;" json:"status"`
	ProcessStatus     int8            `gorm:"column:process_status;not null;default:0;index:idx_topics_user_status,priority:3;index:idx_topics_list_default,priority:2;index:idx_topics_list_rank,priority:2;index:idx_topics_list_popular,priority:2;index:idx_topics_list_new,priority:2;" json:"processStatus"`
	DiscussionState   DiscussionState `gorm:"column:discussion_state;not null;default:0;->" json:"-"`
	ModerationStatus  string          `gorm:"column:moderation_status;type:varchar(16);not null;default:'none';index:idx_topics_review,priority:1" json:"moderationStatus"`
	ModerationVersion uint64          `gorm:"column:moderation_version;not null;default:0" json:"-"`
	ModerationReason  string          `gorm:"column:moderation_reason;type:varchar(512);not null;default:''" json:"-"`
	ModeratedAt       *time.Time      `gorm:"column:moderated_at" json:"-"`
	LikeCount         uint64          `gorm:"column:like_count;not null;default:0;" json:"likeCount"`
	ViewCount         uint64          `gorm:"column:view_count;not null;default:0;index:idx_topics_list_popular,priority:3,sort:desc;" json:"viewCount"`
	PostCount         uint64          `gorm:"column:post_count;not null;default:0;" json:"postCount"`
	ReplyCount        uint64          `gorm:"column:reply_count;not null;default:0;" json:"replyCount"`
	PostSeq           uint64          `gorm:"column:post_seq;not null;default:0;" json:"postSeq"`
	FirstPostId       uint64          `gorm:"column:first_post_id;not null;default:0;" json:"firstPostId"`
	LastPostId        uint64          `gorm:"column:last_post_id;not null;default:0;" json:"lastPostId"`
	LastPostedAt      *time.Time      `gorm:"column:last_posted_at;index:idx_topics_last_posted,sort:desc;" json:"lastPostedAt"`
	PinWeight         int             `gorm:"column:pin_weight;type:int;not null;default:0;index:idx_topics_list_default,priority:3,sort:desc;index:idx_topics_admin_list,priority:1,sort:desc;index:idx_topics_admin_user_list,priority:2,sort:desc;" json:"pinWeight"`
	Excerpt           string          `gorm:"column:excerpt;type:varchar(255);not null;default:'';" json:"excerpt"`
	FirstImageURL     string          `gorm:"column:first_image_url;type:varchar(512);not null;default:'';" json:"firstImageUrl"`
	Posters           []Poster        `gorm:"column:posters;type:text;serializer:json" json:"posters"`
	CreatedAt         time.Time       `gorm:"column:created_at;autoCreateTime;<-:create;index:idx_topics_list_new,priority:3,sort:desc;index:idx_topics_user_created,priority:2,sort:desc;" json:"createdAt"`
	UpdatedAt         time.Time       `gorm:"column:updated_at;autoUpdateTime;index:idx_topics_list_default,priority:4,sort:desc;index:idx_topics_admin_list,priority:2,sort:desc;index:idx_topics_admin_user_list,priority:3,sort:desc;;index:idx_topics_review,priority:2" json:"updatedAt"`
	DeletedAt         gorm.DeletedAt  `gorm:"index:idx_topics_list_default,priority:7" json:"-"`
}

type Poster struct {
	UserID uint64 `json:"user_id"`
}

// InteractionTarget is the read model used by topic interaction commands.
type InteractionTarget struct {
	Id             uint64
	Title          string
	UserId         uint64
	Status         int8
	ProcessStatus  int8
	MainCategoryId uint64
}

// IsPublished mirrors Entity.IsPublished for the interaction read model.
func (t InteractionTarget) IsPublished() bool {
	return t.Status == 1 && t.ProcessStatus == 0
}

func (itself *Entity) TableName() string {
	return tableName
}

// IsPublished reports the runtime publication state used by topic services.
// Soft deletion is intentionally separate because callers use this predicate
// for publication transitions as well as public reads.
func (e Entity) IsPublished() bool {
	return e.Status == 1 && e.ProcessStatus == 0
}

func (itself *Entity) GetPosters() []Poster {
	if len(itself.Posters) == 0 {
		return []Poster{{UserID: itself.UserId}}
	}
	return itself.Posters
}
