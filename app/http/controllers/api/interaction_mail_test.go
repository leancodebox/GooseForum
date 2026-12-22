package api

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	nm "github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
)

func TestPreferenceEditRetainsUnsubscribeLink(t *testing.T) {
	db := dbconnect.Connect()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(db.AutoMigrate(&nm.State{}, &users.EntityComplete{}))
	u := users.MakeUser("mailprefs", "unused", "mailprefs@example.invalid")
	u.IsActivated = users.ActivationSuccess
	check(db.Create(u).Error)
	t.Cleanup(func() { db.Delete(&nm.State{}, "user_id = ?", u.Id); db.Unscoped().Delete(u) })
	p := pageConfig.DefaultInteraction()
	p.Enabled = true
	useMailSettings(t, pageConfig.MailSettingsConfig{EnableMail: true, Interaction: p})
	SaveInteractionPreferences(component.BetterRequest[Subscription]{UserId: u.Id, Params: Subscription{Enabled: true, Types: []string{"mention"}}})
	s, e := nm.Get(u.Id)
	check(e)
	if !s.Enabled || s.Token == "" || s.Address != u.Email {
		t.Fatal("saving preferences must immediately enable mail without SMTP")
	}
	checkViewer := func(want bool) {
		_, enabled, err := users.ViewerState(u.Id, true)
		check(err)
		if enabled != want {
			t.Fatalf("visit tracking: got %v, want %v", enabled, want)
		}
	}
	checkViewer(true)
	SaveInteractionPreferences(component.BetterRequest[Subscription]{UserId: u.Id, Params: Subscription{Enabled: true, Revision: 1, Types: []string{"comment"}}})
	after, e := nm.Get(u.Id)
	check(e)
	if after.Revision != 2 || after.Token != s.Token {
		t.Fatal("edit invalidated subscription")
	}
	action := func(method, token string, want int) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/", nil)
		c.Params = gin.Params{{Key: "action", Value: "stop"}, {Key: "id", Value: fmt.Sprint(u.Id)}, {Key: "token", Value: token}}
		MailAction(c)
		if w.Code != want {
			t.Fatalf("status %d want %d", w.Code, want)
		}
	}
	action("GET", s.Token, 200)
	action("POST", "invalid-token-123456789012", 410)
	checkViewer(true)
	action("POST", s.Token, 200)
	action("POST", s.Token, 200)
	checkViewer(false)
}
