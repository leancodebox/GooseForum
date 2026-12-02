package userservice

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/trustlevel"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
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
	userOnlineWindow     = 120 * time.Second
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
	profile, err := userPublicProfileCache.GetOrLoad(context.Background(), userPublicProfileKey(userID), userPublicProfileTTL, func(context.Context) (UserPublicProfile, error) {
		user, ok := GetUserInfo(userID)
		if !ok {
			return UserPublicProfile{}, errUserNotFound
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
	userInfoCache.Delete(context.Background(), userInfoKey(userID))
	InvalidateUserPublicProfileCache(userID)
}

func ClearUserPublicProfileCache() {
	userPublicProfileCache.Clear(context.Background())
}

func touchUserPublicProfileActivity(userID uint64, lastActiveTime time.Time) {
	if userID == 0 || lastActiveTime.IsZero() {
		return
	}
	userPublicProfileCache.Update(context.Background(), userPublicProfileKey(userID), func(profile UserPublicProfile, found bool) (sharedcache.Change[UserPublicProfile], error) {
		if !found {
			return sharedcache.Keep[UserPublicProfile](), nil
		}
		if lastActiveTime.After(profile.Stats.LastActiveTime) {
			profile.Stats.LastActiveTime = lastActiveTime
		}
		return sharedcache.SetTTL(profile, userPublicProfileTTL), nil
	})
}

func effectiveLastActiveTime(userID uint64, stored time.Time) time.Time {
	recent, ok := recentUserActivity(userID)
	if ok && recent.After(stored) {
		return recent
	}
	return stored
}

func refreshUserInfo(user users.EntityComplete) {
	if user.Id == 0 {
		return
	}
	info := userInfoFromEntity(user)
	userInfoCache.Set(context.Background(), userInfoKey(user.Id), info, userInfoTTL)
	InvalidateUserPublicProfileCache(user.Id)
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
	lastActiveTime := effectiveLastActiveTime(user.Id, stats.LastActiveTime)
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
	userInfoCache.Update(context.Background(), userInfoKey(userID), func(user UserInfo, found bool) (sharedcache.Change[UserInfo], error) {
		if !found {
			return sharedcache.Keep[UserInfo](), nil
		}
		user.WornBadgeCode = badgeCode
		return sharedcache.SetTTL(user, userInfoTTL), nil
	})
	InvalidateUserPublicProfileCache(userID)
	hotdataserve.ClearTopicListCache()
	return true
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
