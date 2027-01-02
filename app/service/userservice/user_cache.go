package userservice

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/batchread"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/bundles/trustlevel"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/http/controllers/transform"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"gorm.io/gorm"
)

const (
	userInfoTTL          = 2 * time.Minute
	userPublicProfileTTL = 2 * time.Minute
	userOnlineWindow     = 5 * time.Minute
)

var errUserNotFound = errors.New("user not found")

// UserInfo is the sanitized user snapshot cached by userservice.
// It intentionally excludes password hashes and model-only deletion metadata.
type UserInfo struct {
	TrustLevel                trustlevel.Level
	TrustLevelLocked          bool
	RestrictionStatus         string
	RestrictionUntil          *time.Time
	HideActivity              bool
	HideTopics                bool
	HideFollowing             bool
	Id                        uint64
	Username                  string
	Email                     string
	Locale                    string
	TokenVersion              uint64
	IsActivated               int8
	RequiresEmailVerification bool
	ActivatedAt               *time.Time
	Nickname                  string
	RoleId                    uint64
	Prestige                  int64
	AvatarUrl                 string
	ProfileCoverUrl           string
	Bio                       string
	Signature                 string
	WebsiteName               string
	Website                   string
	ExternalInformation       users.ExternalInformation
	WornBadgeCode             string
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
}

// UserPublicInfo contains only fields needed by public display surfaces.
type UserPublicInfo struct {
	TrustLevel          trustlevel.Level
	RestrictionStatus   string
	RestrictionUntil    *time.Time
	Id                  uint64
	Username            string
	Nickname            string
	RoleId              uint64
	Prestige            int64
	AvatarUrl           string
	ProfileCoverUrl     string
	Bio                 string
	Signature           string
	WebsiteName         string
	Website             string
	ExternalInformation users.ExternalInformation
	WornBadgeCode       string
	CreatedAt           time.Time
}

type UserPublicProfile struct {
	User      UserPublicInfo
	Stats     userStatistics.Entity
	Badges    []badgeservice.UserBadge
	WornBadge *badgeservice.UserBadge
}

var (
	liveUsers              = batchread.New(users.ByIDs)
	userInfoCache          = sharedcache.NewFenced[UserInfo]("user-info", cacheconfig.Current().UserInfo)
	userPublicProfileCache = sharedcache.New[UserPublicProfile]("user-public-profile", cacheconfig.Current().UserPublicProfile)
)

func GetUserInfo(userID uint64) (UserInfo, bool) {
	user, err := GetUserInfoWithError(userID)
	return user, err == nil
}

// GetUserInfoWithError preserves lookup failures for callers that distinguish missing users.
func GetUserInfoWithError(userID uint64) (UserInfo, error) {
	if userID == 0 {
		return UserInfo{}, gorm.ErrRecordNotFound
	}
	if !sharedcache.SingleInstance() {
		user, err := liveUsers.Get(context.Background(), userID)
		if err != nil {
			return UserInfo{}, err
		}
		if user == nil {
			return UserInfo{}, gorm.ErrRecordNotFound
		}
		return userInfoFromEntity(*user), nil
	}
	return userInfoCache.GetOrLoad(context.Background(), userInfoKey(userID), userInfoTTL, func(context.Context) (UserInfo, error) {
		entity, err := users.Get(userID)
		if err != nil {
			return UserInfo{}, err
		}
		return userInfoFromEntity(entity), nil
	})
}

func GetUserRoleId(userID uint64) (uint64, bool) {
	user, ok := GetUserInfo(userID)
	if !ok {
		return 0, false
	}
	return user.RoleId, true
}

func GetUserCard(userID uint64) (*vo.UserCard, bool) {
	profile, ok := GetUserPublicProfile(userID)
	if !ok {
		return nil, false
	}
	card := buildUserCard(profile)
	return &card, true
}

func GetUserShow(userID uint64) *vo.UserInfoShow {
	if userID == 0 {
		return &vo.UserInfoShow{}
	}
	user, ok := GetUserInfo(userID)
	if !ok {
		return &vo.UserInfoShow{}
	}
	return transform.User2userShow(user.toEntity())
}

func GetUserPublicProfile(userID uint64) (UserPublicProfile, bool) {
	if userID == 0 {
		return UserPublicProfile{}, false
	}
	// Shared profile invalidation may fail. Never derive a public identity
	// or administrator badge from a stale shared copy.
	local := sharedcache.SingleInstance()
	var user UserInfo
	if !local {
		var ok bool
		user, ok = GetUserInfo(userID)
		if !ok {
			return UserPublicProfile{}, false
		}
	}
	profile, err := userPublicProfileCache.GetOrLoad(context.Background(), userPublicProfileKey(userID), userPublicProfileTTL, func(context.Context) (UserPublicProfile, error) {
		if local {
			var ok bool
			user, ok = GetUserInfo(userID)
			if !ok {
				return UserPublicProfile{}, errUserNotFound
			}
		}
		badges := badgeservice.GetUserBadges(userID)
		return UserPublicProfile{
			User:      user.toPublicInfo(),
			Stats:     userStatistics.Get(userID),
			Badges:    badges,
			WornBadge: badgeservice.WornBadgeFromList(badges, user.WornBadgeCode),
		}, nil
	})
	if err != nil {
		return UserPublicProfile{}, false
	}
	if !local {
		profile.User = user.toPublicInfo()
		profile.WornBadge = badgeservice.WornBadgeFromList(profile.Badges, user.WornBadgeCode)
	}
	profile.Badges = cloneUserBadges(profile.Badges)
	profile.WornBadge = cloneUserBadgePtr(profile.WornBadge)
	return profile, true
}

func InvalidateUserPublicProfileCache(userID uint64) {
	if userID == 0 {
		return
	}
	userPublicProfileCache.Delete(context.Background(), userPublicProfileKey(userID))
}

func InvalidateUserCaches(userID uint64) {
	if userID == 0 {
		return
	}
	if sharedcache.SingleInstance() {
		userInfoCache.Delete(context.Background(), userInfoKey(userID))
	}
	InvalidateUserPublicProfileCache(userID)
}

func init() {
	badgeservice.OnDefinitionsChanged(func() {
		userPublicProfileCache.Clear(context.Background())
		hotdataserve.ClearTopicListRows()
	})
}

func touchUserPublicProfileActivity(ctx context.Context, key string, lastActiveTime time.Time) error {
	return userPublicProfileCache.Update(ctx, key, func(profile UserPublicProfile, found bool) (sharedcache.Change[UserPublicProfile], error) {
		if !found || !lastActiveTime.After(profile.Stats.LastActiveTime) {
			return sharedcache.Keep[UserPublicProfile](), nil
		}
		profile.Stats.LastActiveTime = lastActiveTime
		return sharedcache.Replace(profile), nil
	})
}

func userInfoFromEntity(user users.EntityComplete) UserInfo {
	return UserInfo{
		TrustLevel: user.TrustLevel, TrustLevelLocked: user.TrustLevelLocked,
		RestrictionStatus:         user.RestrictionStatus,
		RestrictionUntil:          user.RestrictionUntil,
		Id:                        user.Id,
		Username:                  user.Username,
		Email:                     user.Email,
		Locale:                    user.Locale,
		HideActivity:              user.HideActivity,
		HideTopics:                user.HideTopics,
		HideFollowing:             user.HideFollowing,
		TokenVersion:              user.TokenVersion,
		IsActivated:               user.IsActivated,
		RequiresEmailVerification: user.RequiresEmailVerification,
		ActivatedAt:               user.ActivatedAt,
		Nickname:                  user.Nickname,
		RoleId:                    user.RoleId,
		Prestige:                  user.Prestige,
		AvatarUrl:                 user.AvatarUrl,
		ProfileCoverUrl:           user.ProfileCoverUrl,
		Bio:                       user.Bio,
		Signature:                 user.Signature,
		WebsiteName:               user.WebsiteName,
		Website:                   user.Website,
		ExternalInformation:       user.ExternalInformation,
		WornBadgeCode:             user.WornBadgeCode,
		CreatedAt:                 user.CreatedAt,
		UpdatedAt:                 user.UpdatedAt,
	}
}

func (user UserInfo) toPublicInfo() UserPublicInfo {
	return UserPublicInfo{
		TrustLevel:          user.TrustLevel,
		RestrictionStatus:   user.RestrictionStatus,
		RestrictionUntil:    user.RestrictionUntil,
		Id:                  user.Id,
		Username:            user.Username,
		Nickname:            user.Nickname,
		RoleId:              user.RoleId,
		Prestige:            user.Prestige,
		AvatarUrl:           user.AvatarUrl,
		ProfileCoverUrl:     user.ProfileCoverUrl,
		Bio:                 user.Bio,
		Signature:           user.Signature,
		WebsiteName:         user.WebsiteName,
		Website:             user.Website,
		ExternalInformation: user.ExternalInformation,
		WornBadgeCode:       user.WornBadgeCode,
		CreatedAt:           user.CreatedAt,
	}
}

func (user UserInfo) toEntity() users.EntityComplete {
	return users.EntityComplete{
		TrustLevel: user.TrustLevel, TrustLevelLocked: user.TrustLevelLocked,
		RestrictionStatus:         user.RestrictionStatus,
		RestrictionUntil:          user.RestrictionUntil,
		Id:                        user.Id,
		Username:                  user.Username,
		Email:                     user.Email,
		Locale:                    user.Locale,
		HideActivity:              user.HideActivity,
		HideTopics:                user.HideTopics,
		HideFollowing:             user.HideFollowing,
		TokenVersion:              user.TokenVersion,
		IsActivated:               user.IsActivated,
		RequiresEmailVerification: user.RequiresEmailVerification,
		ActivatedAt:               user.ActivatedAt,
		Nickname:                  user.Nickname,
		RoleId:                    user.RoleId,
		Prestige:                  user.Prestige,
		AvatarUrl:                 user.AvatarUrl,
		ProfileCoverUrl:           user.ProfileCoverUrl,
		Bio:                       user.Bio,
		Signature:                 user.Signature,
		WebsiteName:               user.WebsiteName,
		Website:                   user.Website,
		ExternalInformation:       user.ExternalInformation,
		WornBadgeCode:             user.WornBadgeCode,
		CreatedAt:                 user.CreatedAt,
		UpdatedAt:                 user.UpdatedAt,
	}
}

func (user UserPublicInfo) webAvatarURL() string {
	entity := users.EntityComplete{
		RestrictionStatus: user.RestrictionStatus,
		RestrictionUntil:  user.RestrictionUntil,
		Id:                user.Id,
		Username:          user.Username,
		Nickname:          user.Nickname,
		AvatarUrl:         user.AvatarUrl,
	}
	return entity.GetWebAvatarUrl()
}

func buildUserCard(profile UserPublicProfile) vo.UserCard {
	user := profile.User
	stats := profile.Stats
	lastActiveTime := stats.LastActiveTime
	return vo.UserCard{
		TrustLevel:        int16(user.TrustLevel),
		UserId:            user.Id,
		Username:          user.Username,
		Nickname:          user.Nickname,
		AvatarUrl:         user.webAvatarURL(),
		ProfileCoverUrl:   user.ProfileCoverUrl,
		Bio:               user.Bio,
		Signature:         user.Signature,
		WebsiteName:       user.WebsiteName,
		Website:           user.Website,
		Prestige:          user.Prestige,
		ExternalInfo:      user.ExternalInformation,
		IsAdmin:           userIsAdmin(user.RoleId),
		TopicCount:        stats.TopicCount,
		ReplyCount:        stats.ReplyCount,
		LikeReceivedCount: stats.LikeReceivedCount,
		LikeGivenCount:    stats.LikeGivenCount,
		FollowerCount:     stats.FollowerCount,
		FollowingCount:    stats.FollowingCount,
		CollectionCount:   stats.CollectionCount,
		IsOnline:          time.Since(lastActiveTime) < userOnlineWindow,
		Badges:            cloneUserBadges(profile.Badges),
		WornBadge:         cloneUserBadgePtr(profile.WornBadge),
		LastActiveTime:    lastActiveTime,
		CreatedAt:         user.CreatedAt,
	}
}

func userIsAdmin(roleID uint64) bool {
	return roleID > 0 && permission.CheckRole(roleID, permission.Admin)
}

func cloneUserBadges(items []badgeservice.UserBadge) []badgeservice.UserBadge {
	if len(items) == 0 {
		return []badgeservice.UserBadge{}
	}
	result := make([]badgeservice.UserBadge, len(items))
	copy(result, items)
	return result
}

func SetWornBadge(userID uint64, badgeCode string) bool {
	if userID == 0 {
		return false
	}
	if badgeCode != "" && badgeservice.GetWornBadge(userID, badgeCode) == nil {
		return false
	}
	if err := users.UpdateWornBadgeCode(userID, badgeCode); err != nil {
		return false
	}
	// Invalidate instead of replaying a potentially superseded committed value.
	InvalidateUserCaches(userID)
	hotdataserve.ClearTopicListRows()
	return true
}

func InvalidateBadgeViews(userID uint64) {
	InvalidateUserPublicProfileCache(userID)
	hotdataserve.ClearTopicListRows()
}

func cloneUserBadgePtr(item *badgeservice.UserBadge) *badgeservice.UserBadge {
	if item == nil {
		return nil
	}
	clone := *item
	return &clone
}

func userInfoKey(userID uint64) string {
	return "user:info:" + strconv.FormatUint(userID, 10)
}

func userPublicProfileKey(userID uint64) string {
	return "user:public-profile:" + strconv.FormatUint(userID, 10)
}
