package avatarframes

import (
	db "github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestFrameLifetime(t *testing.T) {
	conn := db.Connect()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(conn.AutoMigrate(&Frame{}, &Grant{}, &users.EntityComplete{}))
	must(Seed(conn))
	user := users.EntityComplete{Username: "frames-test"}
	must(conn.Create(&user).Error)
	uid := user.Id
	t.Cleanup(func() {
		conn.Where("user_id = ?", uid).Delete(&Grant{})
		conn.Unscoped().Delete(&user)
		Toggle("goose", true)
	})
	give := func(code string) Grant {
		g := Grant{Code: code, UserID: uid, GrantedAt: time.Now(), GrantedBy: uid}
		must(Give(g))
		if Give(g) == nil {
			t.Fatal("duplicate")
		}
		items, err := Owned(uid)
		must(err)
		return items[0]
	}
	check := func(want string) {
		t.Helper()
		items, err := Displays([]uint64{uid, uid + 1})
		must(err)
		if want == "" && len(items) == 0 {
			return
		}
		if len(items) != 1 || items[0].URL != "/static/frames/"+want+".webp" || items[0].Wearer != uid {
			t.Fatalf("got %+v want %s", items, want)
		}
	}
	goose := give("goose")
	check("")
	must(Wear(uid, goose.ID))
	// A profile snapshot taken before equipping must not clear the choice.
	must(users.Save(&user))
	owned, err := Owned(uid)
	must(err)
	if len(owned) != 1 || owned[0].Wearer == nil || *owned[0].Wearer != uid {
		t.Fatalf("lost equipped grant after profile save: %+v", owned)
	}
	check("goose")
	must(Toggle("goose", false))
	must(Seed(conn))
	check("")
	if Wear(uid, goose.ID) == nil {
		t.Fatal("disabled frame")
	}
	must(Toggle("goose", true))
	check("goose")
	crown := give("crown")
	must(Wear(uid, crown.ID))
	check("crown")
	foreign := Grant{UserID: uid + 1, Code: "goose", GrantedAt: time.Now()}
	must(conn.Create(&foreign).Error)
	t.Cleanup(func() { conn.Delete(&foreign) })
	if Wear(uid, foreign.ID) == nil {
		t.Fatal("not owned")
	}
	check("crown")
	must(conn.Model(&crown).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	check("")
	if Wear(uid, crown.ID) == nil {
		t.Fatal("expired")
	}
	must(Wear(uid, goose.ID))
	must(Wear(uid, 0))
	check("")
	must(Wear(uid, goose.ID))
	must(Revoke(goose.ID, uid))
	check("")
	if Wear(uid, goose.ID) == nil {
		t.Fatal("revoked")
	}
	give("goose")
	if db.IsSqlite() {
		sql := conn.ToSQL(func(tx *gorm.DB) *gorm.DB { return displayQuery(tx, []uint64{1, 2, 3}).Find(&[]Display{}) })
		var plan []struct{ Detail string }
		must(conn.Raw("EXPLAIN QUERY PLAN " + sql).Scan(&plan).Error)
		t.Logf("frame display: %v", plan)
	}
}
