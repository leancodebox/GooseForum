package vo

import (
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
)

// UserCard is the compact public profile payload used by profile cards.
type UserCard struct {
	TrustLevel        int16  `json:"trustLevel"`
	UserId            uint64 `json:"userId"`
	Username          string `json:"username"`
	Nickname          string `json:"nickname"`
	AvatarUrl         string `json:"avatarUrl"`
	ProfileCoverUrl   string `json:"profileCoverUrl"`
	Bio               string `json:"bio"`
	Signature         string `json:"signature"`
	WebsiteName       string `json:"websiteName"`
	Website           string `json:"website"`
	Prestige          int64  `json:"prestige"`
	IsAdmin           bool   `json:"isAdmin"`
	TopicCount        uint   `json:"topicCount"`
	ReplyCount        uint   `json:"replyCount"`
	LikeReceivedCount uint   `json:"likeReceivedCount"`
	LikeGivenCount    uint   `json:"likeGivenCount"`
	FollowerCount     uint   `json:"followerCount"`
	FollowingCount    uint   `json:"followingCount"`
	CollectionCount   uint   `json:"collectionCount"`
	IsOnline          bool   `json:"isOnline"` // Activity recorded within the last five minutes.
	// IsFollowing and IsSelf are viewer-specific and filled by the controller.
	IsFollowing    bool                      `json:"isFollowing"`
	ExternalInfo   users.ExternalInformation `json:"externalInformation"`
	IsSelf         bool                      `json:"isSelf"`
	Badges         []badgeservice.UserBadge  `json:"badges"`
	WornBadge      *badgeservice.UserBadge   `json:"wornBadge,omitempty"`
	LastActiveTime time.Time                 `json:"lastActiveTime"`
	CreatedAt      time.Time                 `json:"createdAt"`
}
