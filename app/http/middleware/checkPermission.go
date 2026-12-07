package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func CheckPermission(permissionType permission.Enum, alternatives ...permission.Enum) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleId, ok := resolveRoleId(c)
		if !ok {
			return
		}

		allowed := permission.CheckRole(roleId, permissionType)
		for _, alternative := range alternatives {
			if allowed {
				break
			}
			allowed = permission.CheckRole(roleId, alternative)
		}
		if !allowed {
			c.JSON(http.StatusForbidden, component.FailDataCode(
				component.MessagePermissionDenied,
				component.MessageParams{"permission": permissionType.LocalizedName(component.RequestLang(c))}))
			c.Abort()
			return
		}
		c.Next()
	}
}

func CheckAnyPermissionOrNotFound(c *gin.Context) {
	roleId, ok := resolveRoleId(c)
	if !ok {
		return
	}
	if !permission.CheckAnyRole(roleId) {
		forum.RenderNotFoundPage(c, component.MessagePageNotFound)
		c.Abort()
		return
	}
	c.Next()
}

func CheckWritableAccount(c *gin.Context) {
	userId := c.GetUint64("userId")
	if userId == 0 {
		c.JSON(http.StatusUnauthorized, component.FailDataCode(component.MessageAuthRequired, nil))
		c.Abort()
		return
	}

	user, err := users.GetAccountState(userId)
	if err != nil {
		c.JSON(http.StatusForbidden, component.FailDataCode(component.MessagePermissionResolveFailed, nil))
		c.Abort()
		return
	}
	if user.EffectiveRestriction(time.Now()) != users.RestrictionNormal {
		c.JSON(http.StatusForbidden, component.FailDataCode(
			component.MessagePermissionUserFrozen,
			component.MessageParams{
				"action":     "写入",
				"actionCode": string(component.PermissionActionWrite),
				"reason":     user.RestrictionReason,
			},
		))
		c.Abort()
		return
	}
	c.Next()
}

func resolveRoleId(c *gin.Context) (uint64, bool) {
	userId := c.GetUint64("userId")
	if userId == 0 {
		c.JSON(http.StatusUnauthorized, component.FailDataCode(component.MessageAuthRequired, nil))
		c.Abort()
		return 0, false
	}

	if val, exists := c.Get("roleId"); exists {
		if roleId, ok := val.(uint64); ok && roleId != 0 {
			return roleId, true
		}
	}

	roleId, ok := userservice.GetUserRoleId(userId)
	if !ok {
		c.JSON(http.StatusForbidden, component.FailDataCode(component.MessagePermissionResolveFailed, nil))
		c.Abort()
		return 0, false
	}
	return roleId, true
}
