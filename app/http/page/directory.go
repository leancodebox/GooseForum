package page

import (
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/usersearchservice"
)

type CategoryPageProps struct {
	Category   CategoryHeaderPayload `json:"category"`
	Sort       string                `json:"sort"`
	Tabs       []TabPayload          `json:"tabs"`
	Topics     []TopicPayload        `json:"topics"`
	Pagination PaginationPayload     `json:"pagination"`
}

type CategoryHeaderPayload struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	URL         string `json:"url"`
}

type CategoriesPageProps struct {
	Categories []CategoryDirectoryPayload `json:"categories"`
	Total      int                        `json:"total"`
}

type CategoryDirectoryPayload struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	URL         string `json:"url"`
	TopicCount  int64  `json:"topicCount"`
}

type MembersPageProps struct {
	Query       string                   `json:"query,omitempty"`
	Results     []usersearchservice.Hit  `json:"results,omitempty"`
	Members     []MemberDirectoryPayload `json:"members"`
	PreviousURL string                   `json:"previousUrl"`
	Pagination  PaginationPayload        `json:"pagination"`
}

type MemberDirectoryPayload struct {
	ID           uint64                  `json:"id"`
	Username     string                  `json:"username"`
	Nickname     string                  `json:"nickname"`
	AvatarURL    string                  `json:"avatarUrl"`
	WornBadge    *badgeservice.UserBadge `json:"wornBadge,omitempty"`
	Bio          string                  `json:"bio"`
	Prestige     int64                   `json:"prestige"`
	TopicCount   uint                    `json:"topicCount"`
	ReplyCount   uint                    `json:"replyCount"`
	LastActiveAt string                  `json:"lastActiveAt,omitempty"`
	JoinedAt     string                  `json:"joinedAt"`
	URL          string                  `json:"url"`
}
