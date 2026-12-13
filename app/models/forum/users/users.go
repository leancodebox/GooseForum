package users

import (
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/trustlevel"
	"gorm.io/gorm"

	"github.com/leancodebox/GooseForum/app/service/urlconfig"

	"github.com/leancodebox/GooseForum/app/bundles/algorithm"
)

const tableName = "users"

// pid
const pid = "id"

// fieldRoleId
const fieldRoleId = "role_id"

// fieldUsername
const fieldUsername = "username"

// fieldNickname
const fieldNickname = "nickname"

// fieldEmail
const fieldEmail = "email"

// fieldPassword
const fieldPassword = "password"

// fieldMobileAreaCode
const fieldMobileAreaCode = "mobile_area_code"

// fieldMobilePhoneNumber
const fieldMobilePhoneNumber = "mobile_phone_number"

// fieldIsActivated 是否验证通过: 0未激活 1 已激活
const fieldIsActivated = "is_activated"

const (
	ActivationPending = 0
	ActivationSuccess = 1
)

// fieldPrestige 声望
const fieldPrestige = "prestige"

// fieldCreatedAt
const fieldCreatedAt = "created_at"

// fieldUpdatedAt
const fieldUpdatedAt = "updated_at"

// fieldDeletedAt
const fieldDeletedAt = "deleted_at"

type ExternalInformationItem struct {
	Link string `json:"link"`
}

type ExternalInformation struct {
	Github   ExternalInformationItem `json:"github"`
	Weibo    ExternalInformationItem `json:"weibo"`
	Bilibili ExternalInformationItem `json:"bilibili"`
	Twitter  ExternalInformationItem `json:"twitter"`
	LinkedIn ExternalInformationItem `json:"linkedIn"`
	Zhihu    ExternalInformationItem `json:"zhihu"`
}

type EntityComplete struct {
	TrustLevel           trustlevel.Level `gorm:"type:smallint;not null;default:0;index" json:"trustLevel"`
	TrustLevelLocked     bool             `gorm:"not null;default:false" json:"-"`
	TrustVisitDays       uint32           `gorm:"not null;default:0" json:"-"`
	TrustLastVisitDay    string           `gorm:"type:varchar(10);not null;default:''" json:"-"`
	TrustTopicIds        []uint64         `gorm:"type:text;serializer:json" json:"-"`
	TrustVersion         uint64           `gorm:"not null;default:0" json:"-"`
	OAuthRegistrationKey *string          `gorm:"column:oauth_registration_key;type:varchar(64);uniqueIndex" json:"-"`
	// base
	Id                        uint64     `gorm:"primaryKey;column:id;autoIncrement;not null;" json:"id"` //
	Username                  string     `gorm:"column:username;type:varchar(64);not null;" json:"username"`
	UsernameLower             string     `gorm:"column:username_lower;uniqueIndex:ux_users_username_lower;type:varchar(64);not null" json:"-"`
	Email                     string     `gorm:"column:email;type:varchar(128);not null;default:''" json:"email"`
	EmailNormalized           string     `gorm:"column:email_normalized;uniqueIndex:ux_users_email_normalized;type:varchar(128);default:null" json:"-"`
	Password                  string     `gorm:"column:password;type:varchar(128);not null;default:'';" json:"-"`   //
	TokenVersion              uint64     `gorm:"column:token_version;not null;default:0;" json:"-"`                 // 登录令牌版本，改密后自增
	Locale                    string     `gorm:"column:locale;type:varchar(16);not null;default:'';" json:"locale"` // 用户语言偏好
	RestrictionStatus         string     `gorm:"column:restriction_status;type:varchar(16);not null;default:normal" json:"restrictionStatus"`
	RestrictionUntil          *time.Time `gorm:"column:restriction_until" json:"restrictionUntil"`
	RestrictionReason         string     `gorm:"column:restriction_reason;type:varchar(500);not null;default:''" json:"restrictionReason"`
	IsActivated               int8       `gorm:"column:is_activated;not null;default:0;" json:"isActivated"` // 是否验证通过: 0未激活 1 已激活
	RequiresEmailVerification bool       `gorm:"column:requires_email_verification;not null;default:false;" json:"-"`
	ActivatedAt               *time.Time `gorm:"column:activated_at;" json:"activatedAt"`                                             // 激活时间
	IsUnsubscribedSummary     bool       `gorm:"column:is_unsubscribed_summary;not null;default:false;" json:"isUnsubscribedSummary"` //是否退订摘要邮件
	UnsubscribeToken          string     `gorm:"column:unsubscribe_token;type:varchar(64);not null;default:'';" json:"-"`             //退订Token

	// info
	Nickname            string              `gorm:"column:nickname;type:varchar(64);not null;default:'';" json:"nickname"`                                  //
	RoleId              uint64              `gorm:"column:role_id;index:idx_users_role_id;not null;default:0;" json:"roleId"`                               //
	Prestige            int64               `gorm:"column:prestige;type:bigint;not null;default:0;" json:"prestige"`                                        // 声望
	AvatarUrl           string              `gorm:"column:avatar_url;type:varchar(255);" json:"avatarUrl"`                                                  // 头像URL
	ProfileCoverUrl     string              `gorm:"column:profile_cover_url;type:varchar(512);not null;default:'';" json:"profileCoverUrl"`                 // 个人主页封面URL
	Bio                 string              `gorm:"column:bio;type:varchar(500);not null;default:'';" json:"bio"`                                           // 个人简介
	Signature           string              `gorm:"column:signature;type:varchar(255);not null;default:'';" json:"signature"`                               // 署名
	WebsiteName         string              `gorm:"column:website_name;type:varchar(64);not null;default:'';" json:"websiteName"`                           // 个人网站名
	Website             string              `gorm:"column:website;type:varchar(255);not null;default:'';" json:"website"`                                   // 个人网站
	ExternalInformation ExternalInformation `gorm:"column:external_information;type:varchar(2048);default:'{}';serializer:json" json:"externalInformation"` // 外部信息
	WornBadgeCode       string              `gorm:"column:worn_badge_code;type:varchar(64);not null;default:'';" json:"wornBadgeCode"`                      // 当前佩戴的徽章

	HideActivity  bool `gorm:"column:hide_activity;not null;default:false" json:"-"`
	HideTopics    bool `gorm:"column:hide_topics;not null;default:false" json:"-"`
	HideFollowing bool `gorm:"column:hide_following;not null;default:false" json:"-"`

	// status
	CreatedAt time.Time      `gorm:"column:created_at;index;autoCreateTime;<-:create;" json:"createdAt"` //
	UpdatedAt time.Time      `gorm:"column:updated_at;autoUpdateTime;" json:"updatedAt"`
	DeletedAt gorm.DeletedAt //
}

type Identity struct {
	Id       uint64
	Username string
}

func (itself *EntityComplete) GetWebAvatarUrl() string {
	if itself.EffectiveRestriction(time.Now()) != RestrictionNormal {
		return urlconfig.GetBannedAvatar()
	}
	return AvatarFileURL(itself.AvatarUrl)
}

func AvatarFileURL(file string) string {
	if file == "" {
		return ""
	}
	if strings.HasPrefix(file, "/static/pic/") {
		return urlconfig.VersionBuiltinAvatar(file)
	}
	return strings.ReplaceAll(urlconfig.FilePath(file), "\\", "/")
}

func (itself *EntityComplete) TableName() string {
	return tableName
}

func (itself *EntityComplete) SetPassword(password string) *EntityComplete {
	itself.Password, _ = algorithm.MakePassword(password)
	itself.TokenVersion++
	return itself
}

func (itself *EntityComplete) Activate() {
	itself.IsActivated = ActivationSuccess
	activatedAt := time.Now()
	itself.ActivatedAt = &activatedAt
}
