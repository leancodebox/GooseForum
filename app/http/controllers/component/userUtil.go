package component

import (
	"fmt"
	"regexp"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/registrationservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

var (
	usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{4,32}$`)
)

type PermissionAction string

const (
	PermissionActionUploadAttachment PermissionAction = "uploadAttachment"
	PermissionActionPost             PermissionAction = "post"
	PermissionActionComment          PermissionAction = "comment"
	PermissionActionWrite            PermissionAction = "write"
)

var permissionActionFallbacks = map[PermissionAction]string{
	PermissionActionUploadAttachment: "上传附件",
	PermissionActionPost:             "发帖",
	PermissionActionComment:          "评论",
	PermissionActionWrite:            "写入",
}

func ValidateUsername(username string) bool {
	return usernameRegex.MatchString(username)
}

// ValidatePassword 验证密码复杂度
func ValidatePassword(password string, minLength int) error {
	if minLength <= 0 {
		minLength = 8
	}
	if len(password) < minLength {
		return NewMessageError(
			MessageAuthPasswordTooShort,
			fmt.Sprintf("密码长度不能少于%d位", minLength),
			MessageParams{"minLength": minLength},
		)
	}
	if len(password) > 64 {
		return NewMessageError(MessageAuthPasswordTooLong, "密码长度不能超过64位", nil)
	}

	var hasDigit, hasLetter bool
	for i := 0; i < len(password); i++ {
		c := password[i]
		switch {
		case '0' <= c && c <= '9':
			hasDigit = true
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z':
			hasLetter = true
		}
		if hasDigit && hasLetter {
			return nil
		}
	}
	return NewMessageError(MessageAuthPasswordNeedsLetterNumber, "密码必须包含字母和数字", nil)
}

func LoginUserId(c fiber.Ctx) uint64 {
	return fiber.Locals[uint64](c, "userId")
}

const accountKey = "authenticatedAccount"

func SetAuthenticatedAccount(c fiber.Ctx, account users.AccountState) {
	c.Locals(accountKey, account)
}

func AuthenticatedAccount(c fiber.Ctx, id uint64) users.AccountState {
	if c != nil && id != 0 && LoginUserId(c) == id {
		if state := fiber.Locals[users.AccountState](c, accountKey); state.Id == id {
			return state
		}
	}
	return users.AccountState{}
}

func InvalidateRequestTrust(c fiber.Ctx) {
	c.Locals("requestTrustChanged", true)
}

func RequestUser(c fiber.Ctx, id uint64) accesscontrol.UserContext {
	u := accesscontrol.UserContext{ID: id}
	if c != nil && !fiber.Locals[bool](c, "requestTrustChanged") {
		u.Account = AuthenticatedAccount(c, id)
	}
	return u
}

func GetLoginUser(c fiber.Ctx) *vo.UserInfoShow {
	userId := LoginUserId(c)
	return GetUserShowByUserId(userId)
}

func GetUserShowByUserId(userId uint64) *vo.UserInfoShow {
	return userservice.GetUserShow(userId)
}

// CheckUserPermission 统一检查用户操作权限（封禁状态、邮箱验证等）
func CheckUserPermission(userEntity *users.EntityComplete, action PermissionAction) (int, error) {
	if userEntity == nil || userEntity.Id == 0 {
		return 401, NewMessageError(MessageAuthRequired, "用户不存在或未登录", nil)
	}

	actionText := permissionActionFallback(action)

	// 1. 检查用户是否被冻结
	current, stateErr := users.GetAccountState(userEntity.Id)
	if stateErr != nil {
		return 403, NewMessageError(MessagePermissionResolveFailed, "无法读取账号状态", nil)
	}
	if current.EffectiveRestriction(time.Now()) != users.RestrictionNormal {
		return 403, NewMessageError(
			MessagePermissionUserFrozen,
			fmt.Sprintf("您的账号已被封禁，无法进行%s操作", actionText),
			permissionActionParams(action, actionText),
		)
	}

	if userEntity.NeedsEmailVerification(hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification) {
		return 403, NewMessageError(
			MessagePermissionEmailRequired,
			fmt.Sprintf("请先完成邮箱验证后再进行%s操作", actionText),
			permissionActionParams(action, actionText),
		)
	}

	return 200, nil
}

func permissionActionFallback(action PermissionAction) string {
	if text, ok := permissionActionFallbacks[action]; ok {
		return text
	}
	return string(action)
}

func permissionActionParams(action PermissionAction, fallback string) MessageParams {
	return MessageParams{
		"action":     fallback,
		"actionCode": string(action),
	}
}

// ValidateEmailDomain 验证邮箱域名是否符合白名单限制
func ValidateEmailDomain(email string) error {
	securityConfig := hotdataserve.GetSecuritySettingsConfigCache()
	if len(securityConfig.AllowedDomains) == 0 {
		return nil
	}

	_, err := registrationservice.ValidateEmail(email, securityConfig)
	if err == nil {
		return nil
	}
	if err == registrationservice.ErrEmailRequired {
		return NewMessageError(MessageAuthEmailDomainInvalid, "邮箱格式不正确", nil)
	}

	return NewMessageError(
		MessageAuthEmailDomainNotAllowed,
		"该邮箱域名不在允许的注册白名单中",
		nil,
	)
}
