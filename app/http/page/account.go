package page

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
)

type NotificationsPageProps struct {
	Total         int64                 `json:"total"`
	UnreadCount   int64                 `json:"unreadCount"`
	Notifications []NotificationPayload `json:"notifications"`
	Pagination    PaginationPayload     `json:"pagination"`
}

type DraftsPageProps struct {
	Total      int64             `json:"total"`
	Drafts     []DraftPayload    `json:"drafts"`
	Pagination PaginationPayload `json:"pagination"`
}

type DraftPayload struct {
	ID            uint64                 `json:"id"`
	Title         string                 `json:"title"`
	Description   string                 `json:"description"`
	EditURL       string                 `json:"editUrl"`
	ReplyCount    uint64                 `json:"replyCount"`
	ViewCount     uint64                 `json:"viewCount"`
	ProcessStatus int8                   `json:"processStatus"`
	UpdatedAt     string                 `json:"updatedAt"`
	CreatedAt     string                 `json:"createdAt"`
	Categories    []TopicCategoryPayload `json:"categories"`
}

type NotificationPayload struct {
	ID        uint64                                `json:"id"`
	EventType string                                `json:"eventType"`
	IsRead    bool                                  `json:"isRead"`
	CreatedAt string                                `json:"createdAt"`
	Title     string                                `json:"title"`
	Content   string                                `json:"content"`
	Actor     TopicAuthorPayload                    `json:"actor"`
	Topic     *NotificationTopicPayload             `json:"topic,omitempty"`
	Payload   eventNotification.NotificationPayload `json:"payload"`
}

type NotificationTopicPayload struct {
	ID    uint64 `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type MessagesPageProps struct {
	Conversations  []*vo.ChatItemVo        `json:"conversations"`
	SuggestedUsers []UserConnectionPayload `json:"suggestedUsers"`
}

type PrivacySettingsPayload struct {
	ShowActivity  bool `json:"showActivity"`
	ShowTopics    bool `json:"showTopics"`
	ShowFollowing bool `json:"showFollowing"`
}

type AvatarPreset struct {
	File string `json:"file"`
	URL  string `json:"url"`
}

type SettingsPageProps struct {
	AvatarPresets     []AvatarPreset         `json:"avatarPresets"`
	CurrentPresetFile string                 `json:"currentPresetFile"`
	Privacy           PrivacySettingsPayload `json:"privacy"`
	User              *vo.UserDetailedVo     `json:"user"`
	Stats             SettingsStatsPayload   `json:"stats"`
	Tabs              []TabPayload           `json:"tabs"`
}

type SettingsStatsPayload struct {
	TopicCount        uint   `json:"topicCount"`
	ReplyCount        uint   `json:"replyCount"`
	FollowerCount     uint   `json:"followerCount"`
	FollowingCount    uint   `json:"followingCount"`
	LikeReceivedCount uint   `json:"likeReceivedCount"`
	LikeGivenCount    uint   `json:"likeGivenCount"`
	CollectionCount   uint   `json:"collectionCount"`
	CreatedAt         string `json:"createdAt"`
}
