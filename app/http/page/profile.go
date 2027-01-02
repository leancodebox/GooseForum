package page

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
)

type UserProfileProps struct {
	User         *vo.UserCard             `json:"user"`
	Section      string                   `json:"section"`
	ActivityTab  string                   `json:"activityTab"`
	Tabs         []TabPayload             `json:"tabs"`
	ActivityTabs []TabPayload             `json:"activityTabs"`
	Pagination   PaginationPayload        `json:"pagination"`
	Badges       []badgeservice.UserBadge `json:"badges"`
	Topics       []TopicPayload           `json:"topics"`
	Activities   []UserActivityPayload    `json:"activities"`
	Likes        []UserLikePayload        `json:"likes"`
	Following    []UserConnectionPayload  `json:"following"`
	Followers    []UserConnectionPayload  `json:"followers"`
	IsOwnProfile bool                     `json:"isOwnProfile"`
	CanMessage   bool                     `json:"canMessage"`
	CanFollow    bool                     `json:"canFollow"`
	MessageURL   string                   `json:"messageUrl"`
	SettingsURL  string                   `json:"settingsUrl"`
}

type UserActivityPayload struct {
	ID             uint64 `json:"id"`
	Action         int    `json:"action"`
	SubjectType    string `json:"subjectType"`
	SubjectID      uint64 `json:"subjectId"`
	ContentPreview string `json:"contentPreview"`
	URL            string `json:"url"`
	Label          string `json:"label"`
	CreatedAt      string `json:"createdAt"`
}

type UserLikePayload struct {
	ID      uint64 `json:"id"`
	TopicID uint64 `json:"topicId"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	LikedAt string `json:"likedAt"`
}

type UserConnectionPayload struct {
	ID        uint64 `json:"id"`
	Username  string `json:"username"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
	Bio       string `json:"bio"`
	URL       string `json:"url"`
}
