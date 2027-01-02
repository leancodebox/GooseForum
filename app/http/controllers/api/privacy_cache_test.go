package api

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func TestPrivacyWriteCannotRepublishRevokedRole(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&users.EntityComplete{}); err != nil {
		t.Fatal(err)
	}
	user := users.EntityComplete{Username: "privacy-revoke", RoleId: 111}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&user)
	defer userservice.InvalidateUserCaches(user.Id)
	req := component.BetterRequest[EditUserPrivacyReq]{UserId: user.Id, Params: EditUserPrivacyReq{ShowTopics: new(false), ShowFollowing: new(false)}}
	if before, err := req.GetUser(); err != nil || before.RoleId != 111 {
		t.Fatal(err)
	}
	if err := db.Model(&user).Update("role_id", 222).Error; err != nil {
		t.Fatal(err)
	}
	userservice.InvalidateUserCaches(user.Id)
	if r := EditUserPrivacy(req); r.Data.Code != component.SUCCESS {
		t.Fatal(r)
	}
	if id, ok := userservice.GetUserRoleId(user.Id); !ok || id != 222 {
		t.Fatalf("role after privacy write=%d", id)
	}
}
