package avatarframes

import (
	"strconv"
	"testing"
	"time"

	db "github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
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
		if len(items) != 1 || items[0].URL != want || items[0].Wearer != uid {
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
	check("/static/frames/goose.svg")
	must(Toggle("goose", false))
	must(conn.Model(&Frame{}).Where("code = ?", "goose").Update("url", "/static/frames/goose.webp").Error)
	must(Seed(conn))
	check("")
	if Wear(uid, goose.ID) == nil {
		t.Fatal("disabled frame")
	}
	must(Toggle("goose", true))
	check("/static/frames/goose.svg")
	crown := give("crown")
	must(Wear(uid, crown.ID))
	check("/static/frames/crown.svg")
	must(conn.Model(&Frame{}).Where("code = ?", "crown").Update("url", "/static/frames/crown.webp").Error)
	check("/static/frames/crown.webp")
	must(Seed(conn))
	check("/static/frames/crown.svg")
	foreign := Grant{UserID: uid + 1, Code: "goose", GrantedAt: time.Now()}
	must(conn.Create(&foreign).Error)
	t.Cleanup(func() { conn.Delete(&foreign) })
	if Wear(uid, foreign.ID) == nil {
		t.Fatal("not owned")
	}
	check("/static/frames/crown.svg")
	must(conn.Model(&crown).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	check("")
	if Wear(uid, crown.ID) == nil {
		t.Fatal("expired")
	}
	must(Wear(uid, goose.ID))
	must(Wear(uid, 0))
	check("")
	must(Wear(uid, goose.ID))
	must(Revoke(goose.ID, uid, ""))
	check("")
	if Wear(uid, goose.ID) == nil {
		t.Fatal("revoked")
	}
	give("goose")
	for _, code := range []string{"peek", "comet"} {
		g := give(code)
		must(Wear(uid, g.ID))
		rows, err := Displays([]uint64{uid})
		must(err)
		if len(rows) != 1 || rows[0].URL != "/static/frames/motion/"+code+".svg" {
			t.Fatalf("motion frame %s: %+v", code, rows)
		}
	}
	if db.IsSqlite() {
		sql := conn.ToSQL(func(tx *gorm.DB) *gorm.DB { return displayQuery(tx, []uint64{1, 2, 3}).Find(&[]Display{}) })
		var plan []struct{ Detail string }
		must(conn.Raw("EXPLAIN QUERY PLAN " + sql).Scan(&plan).Error)
		t.Logf("frame display: %v", plan)
	}
}

func TestFrameRecipients(t *testing.T) {
	conn := db.Connect()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(conn.AutoMigrate(&Grant{}, &users.EntityComplete{}))
	user := users.EntityComplete{Username: "Frame_Reader", UsernameLower: "frame_reader"}
	must(conn.Create(&user).Error)
	code := "test-recipients-" + strconv.FormatUint(user.Id, 10)
	t.Cleanup(func() {
		conn.Where("code = ? AND user_id = ?", code, user.Id).Delete(&Grant{})
		conn.Unscoped().Delete(&user)
	})
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	add := func(expiry *time.Time) Grant {
		g := Grant{UserID: user.Id, Code: code, Reason: "event", GrantedAt: now.Add(-2 * time.Hour), GrantedBy: user.Id, ExpiresAt: expiry}
		must(conn.Create(&g).Error)
		return g
	}
	for i := 0; i < 20; i++ {
		add(&past)
	}
	revoked := add(nil)
	must(Revoke(revoked.ID, user.Id, "duplicate"))
	if Revoke(revoked.ID, user.Id, "again") == nil {
		t.Fatal("double revoke")
	}
	current := add(&future)
	q := RecipientQuery{Code: code, Page: 1, Search: "FRAME_"}
	check := func(total int64, n int) []Recipient {
		t.Helper()
		result, err := Recipients(q)
		must(err)
		if result.Total != total || len(result.List) != n {
			t.Fatalf("%+v: got %d/%d", q, len(result.List), result.Total)
		}
		return result.List
	}
	r := check(1, 1)[0]
	if r.ID != current.ID || r.Username != user.Username || r.GrantedByName != user.Username {
		t.Fatalf("identity: %+v", r)
	}
	q.Search = "%"
	check(0, 0)
	q.Search = strconv.FormatUint(user.Id, 10)
	q.Duration = "forever"
	check(0, 0)
	q.History = true
	r = check(1, 1)[0]
	if r.RevokeReason != "duplicate" || r.Reason != "event" {
		t.Fatalf("reasons: %+v", r)
	}
	q.Duration = "limited"
	check(21, 20)
	q.Search = ""
	q.Duration = "all"
	first := check(22, 20)
	q.Page = 2
	if last := check(22, 2); last[0].ID >= first[19].ID {
		t.Fatal("overlapping pages")
	}
}
