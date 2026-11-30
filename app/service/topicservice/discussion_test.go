package topicservice

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"gorm.io/gorm"
)

func TestOrdinaryReadersDiscussionCapabilitiesDoNotQuery(t *testing.T) {
	db := dbconnect.Connect()
	const callback = "test:discussion-capabilities"
	if err := db.Callback().Query().After("gorm:query").Register(callback, func(tx *gorm.DB) {
		t.Errorf("unexpected query while computing discussion permissions: %s", tx.Statement.SQL.String())
	}); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove(callback)

	topic := topics.Entity{Id: 1, UserId: 11, Status: 1, MainCategoryId: 7}
	for _, account := range []users.AccountState{{}, {Id: 22, IsActivated: users.ActivationSuccess}} {
		DiscussionCapabilities(account, &topic, accesscontrol.Snapshot{})
	}
}
