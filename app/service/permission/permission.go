package permission

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/batchread"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/datastruct"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/samber/lo"
)

var rolePermissionCache = sharedcache.NewFenced[[]Enum]("role-permission", cacheconfig.Current().RolePermission)

type Enum int

// i18nKey returns the stable translation key for the permission label.
func (receiver Enum) i18nKey() string {
	switch receiver {
	case Admin:
		return "permission.admin"
	case UserManager:
		return "permission.userManager"
	case TopicsManager:
		return "permission.topicsManager"
	case PageManager:
		return "permission.pageManager"
	case RoleManager:
		return "permission.roleManager"
	case SiteManager:
		return "permission.siteManager"
	}
	return ""
}

// Name returns the permission label in the fallback locale (zh). Prefer
// LocalizedName when a request locale is available.
func (receiver Enum) Name() string {
	return receiver.LocalizedName(i18n.Fallback)
}

// LocalizedName returns the permission label translated into lang.
func (receiver Enum) LocalizedName(lang string) string {
	key := receiver.i18nKey()
	if key == "" {
		return ""
	}
	return i18n.T(lang, key)
}

func (receiver Enum) Id() uint64 {
	return uint64(receiver)
}

const (
	Admin Enum = iota
	UserManager
	TopicsManager
	PageManager
	RoleManager
	SiteManager
)

func BuildOptions(lang string) []datastruct.Option[string, Enum] {
	return lo.Map(lo.RangeFrom(int(Admin), int(SiteManager-Admin+1)), func(i int, _ int) datastruct.Option[string, Enum] {
		item := Enum(i)
		name := item.LocalizedName(lang)
		return datastruct.Option[string, Enum]{Name: name, Label: name, Value: item}
	})
}

func All() []Enum {
	return lo.Map(lo.RangeFrom(int(Admin), int(SiteManager-Admin+1)), func(i int, _ int) Enum {
		return Enum(i)
	})
}

var livePermissions = batchread.New(rolePermissionRs.ActivePermissions)

func GetPermissionByRoleId(roleId uint64) []Enum {
	ctx := context.Background()
	load := func(ctx context.Context) ([]Enum, error) {
		ids, err := livePermissions.Get(ctx, roleId)
		if err != nil {
			return nil, err
		}
		return lo.Map(ids, func(id uint64, _ int) Enum { return Enum(id) }), nil
	}
	var value []Enum
	var err error
	if sharedcache.SingleInstance() {
		value, err = rolePermissionCache.GetOrLoad(ctx, fmt.Sprintf("role_permission:%d", roleId), 10*time.Minute, load)
	} else {
		value, err = load(ctx)
	}
	if err != nil {
		slog.Error("read role permissions", "err", err)
	}
	return value
}

func InvalidateRole(roleId uint64) {
	if sharedcache.SingleInstance() {
		rolePermissionCache.Delete(context.Background(), fmt.Sprintf("role_permission:%d", roleId))
	}
}

// CheckRole 检查某人是否有某权限
func CheckRole(roleId uint64, permission Enum, alternatives ...Enum) bool {
	pList := GetPermissionByRoleId(roleId)
	if len(pList) == 0 {
		return false
	}
	if slices.Contains(pList, permission) || slices.Contains(pList, Admin) {
		return true
	}
	for _, p := range alternatives {
		if slices.Contains(pList, p) {
			return true
		}
	}
	return false
}

func CheckAnyRole(roleId uint64) bool {
	all := All()
	for _, item := range GetPermissionByRoleId(roleId) {
		if slices.Contains(all, item) {
			return true
		}
	}
	return false
}
