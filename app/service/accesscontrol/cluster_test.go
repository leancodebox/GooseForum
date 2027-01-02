package accesscontrol

import (
	"os"
	"os/exec"
	"testing"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func TestClusterGrantRevocationWithoutInvalidation(t *testing.T) {
	url, _ := redistest.Probe(t)
	if os.Getenv("GF_GRANT_CHILD") == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestClusterGrantRevocationWithoutInvalidation$")
		cmd.Env = append(os.Environ(), "GF_GRANT_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	preferences.Set("cache.driver", "redis")
	preferences.Set("cache.redis.url", url)
	preferences.Set("cache.redis.prefix", uuid.NewString())
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&categoryGroupPermissions.Entity{}, &accessGroups.Entity{}, &role.Entity{}, &rolePermissionRs.Entity{}, &users.EntityComplete{}, &imUserChatConfigs.Entity{}, &accessGroupMembers.Entity{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{accessGroups.SystemKeyEveryone, accessGroups.SystemKeyRegistered} {
		row := accessGroups.Entity{Id: uint64(100 + i), SystemKey: &key, Name: key, Status: accessGroups.StatusEnabled}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		defer db.Delete(&row)
	}
	grant := categoryGroupPermissions.Entity{CategoryId: 44, AccessGroupId: 100, PermissionLevel: categoryGroupPermissions.PermissionRead, Status: categoryGroupPermissions.StatusEnabled}
	if e := db.Create(&grant).Error; e != nil {
		t.Fatal(e)
	}
	if s, e := Resolve(0); e != nil || !s.CanReadCategory(44) {
		t.Fatal("grant missing", e)
	}
	if s, e := (UserContext{}).ResolveForPage(); e != nil || !s.CanReadCategory(44) {
		t.Fatal("page grant missing", e)
	}
	if e := db.Delete(&grant).Error; e != nil {
		t.Fatal(e)
	}
	if s, e := Resolve(0); e != nil || s.CanReadCategory(44) {
		t.Fatal("stale grant", e)
	}

	InvalidateGroup(grant.AccessGroupId)
	if s, e := (UserContext{}).ResolveForPage(); e != nil || s.CanReadCategory(44) {
		t.Fatal("stale page grant", e)
	}

	group := accessGroups.Entity{Name: "private", Status: accessGroups.StatusEnabled}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&group)
	member := accessGroupMembers.Entity{AccessGroupId: group.Id, UserId: 10, Status: accessGroupMembers.StatusEnabled}
	if err := db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&member)
	customGrant := categoryGroupPermissions.Entity{CategoryId: 45, AccessGroupId: group.Id, PermissionLevel: categoryGroupPermissions.PermissionManage, Status: categoryGroupPermissions.StatusEnabled}
	if err := db.Create(&customGrant).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&customGrant)
	viewer := UserContext{ID: 10, Account: users.AccountState{Id: 10}}
	if s, err := Default.resolveBase(viewer); err != nil || !s.CanReadCategory(45) {
		t.Fatal("member grant missing", err)
	}
	if s, err := Resolve(0); err != nil || s.CanReadCategory(45) {
		t.Fatal("guest inherited member grant", err)
	}
	viewer.page = true
	if s, err := Default.resolveBase(viewer); err != nil || !s.CanReadCategory(45) {
		t.Fatal("private page grant missing", err)
	}
	if err := db.Model(&member).Update("status", accessGroupMembers.StatusDisabled).Error; err != nil {
		t.Fatal(err)
	}
	if s, err := Default.resolveBase(viewer); err != nil || s.CanReadCategory(45) {
		t.Fatal("membership revocation missed", err)
	}
	viewer.page = false
	if s, err := Default.resolveBase(viewer); err != nil || s.CanReadCategory(45) {
		t.Fatal("strict membership revocation missed", err)
	}
	chat := imUserChatConfigs.Entity{UserId: 10, ConvId: 20}
	if err := db.Create(&chat).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&chat)
	if !imUserChatConfigs.CanAccessConversation(10, 20) {
		t.Fatal("chat grant missing")
	}
	if err := db.Model(&chat).Update("is_deleted", 1).Error; err != nil {
		t.Fatal(err)
	}
	if imUserChatConfigs.CanAccessConversation(10, 20) {
		t.Fatal("stale chat grant")
	}
	r := role.Entity{RoleName: "temporary", Effective: 1}
	if err := db.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&r)
	g := rolePermissionRs.Entity{RoleId: r.Id, PermissionId: permission.Admin.Id(), Effective: 1}
	if err := db.Create(&g).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&g)
	u := users.EntityComplete{Username: "temporary", RoleId: r.Id}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&u)
	if info, ok := userservice.GetUserInfo(u.Id); !ok || info.RoleId != r.Id {
		t.Fatal("display cache not primed")
	}
	if snap, err := Default.resolveBase(UserContext{ID: u.Id}); err != nil || !snap.HasGlobalManage() {
		t.Fatal("active role missing")
	}
	if err := db.Model(&u).Update("role_id", 0).Error; err != nil {
		t.Fatal(err)
	}
	// Missing invalidation may stale the display, never the authorization.
	if info, ok := userservice.GetUserInfo(u.Id); !ok || info.RoleId != r.Id {
		t.Fatal("display cache bypassed")
	}
	if snap, err := Default.resolveBase(UserContext{ID: u.Id}); err != nil || snap.HasGlobalManage() {
		t.Fatal("display role granted access", err)
	}
	userservice.InvalidateUserCaches(u.Id)
	if info, ok := userservice.GetUserInfo(u.Id); !ok || info.RoleId != 0 {
		t.Fatal("role display not invalidated")
	}
	if id, ok := userservice.GetUserRoleId(u.Id); !ok || id != 0 {
		t.Fatalf("stale user role %d", id)
	}
	if !permission.Allows(permission.PagePermissions(r.Id), permission.Admin) {
		t.Fatal("active page role missing")
	}
	if err := db.Model(&r).Update("effective", 0).Error; err != nil {
		t.Fatal(err)
	}
	if permission.Allows(permission.PagePermissions(r.Id), permission.Admin) {
		t.Fatal("disabled role still grants page admin")
	}
	if permission.CheckRole(r.Id, permission.Admin) {
		t.Fatal("disabled role still grants admin")
	}
}
