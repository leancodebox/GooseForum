package page

import (
	"strings"

	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
)

type TopicPayload struct {
	ID               uint64                 `json:"id"`
	Title            string                 `json:"title"`
	Description      string                 `json:"description"`
	FirstImageURL    string                 `json:"firstImageUrl,omitempty"`
	URL              string                 `json:"url"`
	PinWeight        int                    `json:"pinWeight"`
	ProcessStatus    int8                   `json:"processStatus"`
	DiscussionClosed bool                   `json:"discussionClosed"`
	IsQuestion       bool                   `json:"isQuestion,omitempty"`
	Solved           *bool                  `json:"solved,omitempty"`
	Author           TopicAuthorPayload     `json:"author"`
	Participants     []TopicAuthorPayload   `json:"participants"`
	Categories       []TopicCategoryPayload `json:"categories"`
	ReplyCount       uint64                 `json:"replyCount"`
	ViewCount        uint64                 `json:"viewCount"`
	ActivityText     string                 `json:"activityText"`
	LastUpdateTime   string                 `json:"lastUpdateTime"`
	Unseen           bool                   `json:"unseen,omitempty"`
}

type TopicAuthorPayload struct {
	ID        uint64                  `json:"id"`
	Username  string                  `json:"username"`
	Nickname  string                  `json:"nickname"`
	AvatarURL string                  `json:"avatarUrl"`
	WornBadge *badgeservice.UserBadge `json:"wornBadge,omitempty"`
}

func (author TopicAuthorPayload) DisplayName() string {
	if name := strings.TrimSpace(author.Nickname); name != "" {
		return name
	}
	return author.Username
}

type TopicCategoryPayload struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Color string `json:"color"`
	Icon  string `json:"icon,omitempty"`
}

type TopicDetailProps struct {
	Answers     []solutions.VisibleAnswer `json:"answers,omitempty"`
	Topic       TopicDetailPayload        `json:"topic"`
	PostStream  PostWindowPayload         `json:"postStream"`
	HotTopics   []TopicPayload            `json:"hotTopics"`
	Permissions TopicPermissions          `json:"permissions"`
}

type TopicDetailPayload struct {
	ID                       uint64                 `json:"id"`
	Title                    string                 `json:"title"`
	Description              string                 `json:"description"`
	FirstImageURL            string                 `json:"firstImageUrl,omitempty"`
	URL                      string                 `json:"url"`
	TopicStatus              int8                   `json:"topicStatus"`
	ProcessStatus            int8                   `json:"processStatus"`
	IsQuestion               bool                   `json:"isQuestion,omitempty"`
	DiscussionClosed         bool                   `json:"discussionClosed"`
	DiscussionClosedByAuthor bool                   `json:"discussionClosedByAuthor,omitempty"`
	Author                   TopicAuthorPayload     `json:"author"`
	Participants             []TopicAuthorPayload   `json:"participants"`
	Categories               []TopicCategoryPayload `json:"categories"`
	ReplyCount               uint64                 `json:"replyCount"`
	MaxPostNo                uint64                 `json:"maxPostNo"`
	ViewCount                uint64                 `json:"viewCount"`
	LikeCount                uint64                 `json:"likeCount"`
	IsLiked                  bool                   `json:"isLiked"`
	IsBookmarked             bool                   `json:"isBookmarked"`
	IsWatched                bool                   `json:"isWatched"`
	CreatedAt                string                 `json:"createdAt"`
	UpdatedAt                string                 `json:"updatedAt"`
	LastPostedAt             string                 `json:"lastPostedAt"`
}

type PostPayload struct {
	Attachments     []attachments.Info `json:"attachments"`
	Version         uint64             `json:"version"`
	SourceVersion   uint8              `json:"sourceVersion"`
	ID              uint64             `json:"id"`
	TopicID         uint64             `json:"topicId"`
	PostNo          uint64             `json:"postNo"`
	Content         string             `json:"content"`
	RenderedContent string             `json:"renderedContent"`
	ProcessStatus   int8               `json:"processStatus"`
	IsHidden        bool               `json:"isHidden"`
	CanModerate     bool               `json:"canModerate"`
	Author          TopicAuthorPayload `json:"author"`
	CreatedAt       string             `json:"createdAt"`
	ReplyToPostID   uint64             `json:"replyToPostId,omitempty"`
	ReplyToUserID   uint64             `json:"replyToUserId,omitempty"`
	ReplyToUsername string             `json:"replyToUsername,omitempty"`
	IsOwnPost       bool               `json:"isOwnPost"`
	UpdatedAt       string             `json:"updatedAt"`
}

type ReplyTargetPayload struct {
	ID              uint64             `json:"id"`
	PostNo          uint64             `json:"postNo,omitempty"`
	Author          TopicAuthorPayload `json:"author"`
	RenderedContent string             `json:"renderedContent,omitempty"`
	Unavailable     bool               `json:"unavailable,omitempty"`
}

type PostWindowPayload struct {
	Posts        []PostPayload        `json:"posts"`
	ReplyTargets []ReplyTargetPayload `json:"replyTargets"`
	AnchorPostID uint64               `json:"anchorPostId,omitempty"`
	BeforePostNo uint64               `json:"beforePostNo,omitempty"`
	AfterPostNo  uint64               `json:"afterPostNo,omitempty"`
	HasBefore    bool                 `json:"hasBefore"`
	HasAfter     bool                 `json:"hasAfter"`
	Total        int64                `json:"total"`
	MaxPostNo    uint64               `json:"maxPostNo"`
}

type TopicPermissions struct {
	topicservice.DiscussionPermissions
	IsOwnTopic       bool `json:"isOwnTopic"`
	CanPost          bool `json:"canPost"`
	CanModerateTopic bool `json:"canModerateTopic"`
}
