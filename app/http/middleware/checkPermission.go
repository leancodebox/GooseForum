package middleware

import (
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func CheckPermission(permissionType permission.Enum, alternatives ...permission.Enum) fiber.Handler {
	return func(c fiber.Ctx) error {
		roleId, ok := resolveRoleId(c)
		if !ok {
			return nil
		}

		allowed := permission.CheckRole(roleId, permissionType)
		for _, alternative := range alternatives {
			if allowed {
				break
			}
			allowed = permission.CheckRole(roleId, alternative)
		}
		if !allowed {
			c.Status(http.StatusForbidden).JSON(component.FailDataCode(
				component.MessagePermissionDenied,
				component.MessageParams{"permission": permissionType.LocalizedName(component.RequestLang(c))}))
			return nil
		}
		return c.Next()
	}
}

func CheckAnyPermissionOrNotFound(c fiber.Ctx) error {
	roleId, ok := resolveRoleId(c)
	if !ok {
		return nil
	}
	if !permission.CheckAnyRole(roleId) {
		forum.RenderNotFoundPage(c, component.MessagePageNotFound)
		return nil
	}
	return c.Next()
}

func CheckWritableAccount(c fiber.Ctx) error {
	userId := fiber.Locals[uint64](c, "userId")
	if userId == 0 {
		c.Status(http.StatusUnauthorized).JSON(component.FailDataCode(component.MessageAuthRequired, nil))
		return nil
	}

	user, err := users.GetAccountState(userId)
	if err != nil {
		c.Status(http.StatusForbidden).JSON(component.FailDataCode(component.MessagePermissionResolveFailed, nil))
		return nil
	}
	if user.EffectiveRestriction(time.Now()) != users.RestrictionNormal {
		c.Status(http.StatusForbidden).JSON(component.FailDataCode(
			component.MessagePermissionUserFrozen,
			component.MessageParams{
				"action":     "写入",
				"actionCode": string(component.PermissionActionWrite),
				"reason":     user.RestrictionReason,
			},
		))
		return nil
	}
	return c.Next()
}

func resolveRoleId(c fiber.Ctx) (uint64, bool) {
	userId := fiber.Locals[uint64](c, "userId")
	if userId == 0 {
		c.Status(http.StatusUnauthorized).JSON(component.FailDataCode(component.MessageAuthRequired, nil))
		return 0, false
	}

	if roleId := fiber.Locals[uint64](c, "roleId"); roleId != 0 {
		return roleId, true
	}

	roleId, ok := userservice.GetUserRoleId(userId)
	if !ok {
		c.Status(http.StatusForbidden).JSON(component.FailDataCode(component.MessagePermissionResolveFailed, nil))
		return 0, false
	}
	return roleId, true
}
