package imUserChatConfigs

import (
	"errors"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"gorm.io/gorm"
)

func TestGetUserConfigsUsesIDAsStableTieBreaker(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	const userID = uint64(981001)
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	configs := []Entity{
		{UserId: userID, PeerId: 981002, ConvId: 981002, UpdatedAt: now},
		{UserId: userID, PeerId: 981003, ConvId: 981003, UpdatedAt: now},
	}
	if err := db.Create(&configs).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Where("user_id = ?", userID).Delete(&Entity{}) })

	got := GetUserConfigs(userID)
	if len(got) != 2 || got[0].Id != configs[1].Id || got[1].Id != configs[0].Id {
		t.Fatalf("configs=%v, want descending id order for equal updated_at", got)
	}
}

func TestConversationAccessRecoversAfterQueryError(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	entry := Entity{UserId: 981010, PeerId: 981011, ConvId: 981012}
	if err := db.Create(&entry).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Delete(&entry)
		InvalidateConversationAccess(entry.UserId, entry.ConvId)
	})
	failNext := true
	const name = "test:conversation_access_read_error"
	if err := db.Callback().Query().Before("gorm:query").Register(name, func(tx *gorm.DB) {
		if failNext && tx.Statement.Table == tableName {
			failNext = false
			tx.AddError(errors.New("temporary query failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Query().Remove(name) })
	if CanAccessConversation(entry.UserId, entry.ConvId) {
		t.Fatal("query failure granted access")
	}
	if !CanAccessConversation(entry.UserId, entry.ConvId) {
		t.Fatal("query failure cached an access denial")
	}
}
