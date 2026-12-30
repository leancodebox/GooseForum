package chatwrite

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/chat/imConversations"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"github.com/leancodebox/GooseForum/app/models/chat/messages"
	"gorm.io/gorm"
)

func chatDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "chat.db")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := db.AutoMigrate(&imConversations.Entity{}, &imUserChatConfigs.Entity{}, &messages.Entity{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMessageFailureRollsBackConversationAndReadState(t *testing.T) {
	db := chatDB(t)
	failure := errors.New("write failure")
	reject := func(tx *gorm.DB) {
		if tx.Statement.Table == "messages" {
			tx.AddError(failure)
		}
	}
	if err := db.Callback().Create().Before("gorm:create").Register("test:reject", reject); err != nil {
		t.Fatal(err)
	}
	assertRejected := func() {
		t.Helper()
		if conv, msg, err := send(db, 1, 2, "rejected", 1); !errors.Is(err, failure) || conv != 0 || msg != 0 {
			t.Fatalf("send=%d %d %v", conv, msg, err)
		}
	}
	assertRejected()
	for _, model := range []any{&imConversations.Entity{}, &imUserChatConfigs.Entity{}, &messages.Entity{}} {
		var n int64
		if err := db.Model(model).Count(&n).Error; err != nil || n != 0 {
			t.Fatalf("%T count=%d err=%v", model, n, err)
		}
	}
	if err := db.Callback().Create().Remove("test:reject"); err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("文", 300)
	conv, msg, err := send(db, 1, 2, content, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Create().Before("gorm:create").Register("test:reject", reject); err != nil {
		t.Fatal(err)
	}
	assertRejected()
	if err := db.Callback().Update().Before("gorm:update").Register("test:reject", reject); err != nil {
		t.Fatal(err)
	}
	if err := markRead(db, 2, conv); !errors.Is(err, failure) {
		t.Fatalf("read error=%v", err)
	}
	var c imConversations.Entity
	var m messages.Entity
	var u imUserChatConfigs.Entity
	if err := db.First(&c, conv).Error; err != nil || c.LastMsgContent != strings.Repeat("文", 255) {
		t.Fatal(c, err)
	}
	if err := db.First(&m, msg).Error; err != nil || m.Content != content || m.IsRead != 0 {
		t.Fatal(m, err)
	}
	if err := db.Where("user_id = ?", 2).First(&u).Error; err != nil || u.UnreadCount != 1 {
		t.Fatal(u, err)
	}
}

func TestConcurrentFirstSendAndMarkRead(t *testing.T) {
	db := chatDB(t)
	results := make(chan error, 2)
	for _, id := range []uint64{1, 2} {
		go func() { _, _, err := send(db, id, 3-id, "first", 1); results <- err }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	var conversations []imConversations.Entity
	if err := db.Find(&conversations).Error; err != nil || len(conversations) != 1 {
		t.Fatal(conversations, err)
	}
	id := conversations[0].Id
	var msgs []messages.Entity
	if err := db.Where("conv_id = ?", id).Find(&msgs).Error; err != nil || len(msgs) != 2 || msgs[0].SenderId == msgs[1].SenderId {
		t.Fatal(msgs, err)
	}
	for range 8 {
		go func() { _, _, err := send(db, 1, 2, "new", 1); results <- err }()
		go func() { results <- markRead(db, 2, id) }()
		for range 2 {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}
		var unread int64
		var cfg imUserChatConfigs.Entity
		if err := db.Model(&messages.Entity{}).Where("conv_id = ? AND sender_id = 1 AND is_read = 0", id).Count(&unread).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Where("user_id = 2 AND conv_id = ?", id).First(&cfg).Error; err != nil || int64(cfg.UnreadCount) != unread || unread > 1 {
			t.Fatalf("cfg=%+v unread=%d err=%v", cfg, unread, err)
		}
	}
}

func TestFirstSendRetriesOnlyMembershipConflict(t *testing.T) {
	db := chatDB(t)
	attempts := 0
	if err := db.Callback().Create().Before("gorm:create").Register("test:conflict", func(tx *gorm.DB) {
		if tx.Statement.Table == "im_user_chat_configs" {
			attempts++
			if attempts == 1 {
				tx.AddError(gorm.ErrDuplicatedKey)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := send(db, 2, 1, "first", 1); err != nil || attempts != 2 {
		t.Fatalf("attempts=%d error=%v", attempts, err)
	}
	for model, want := range map[any]int64{&imConversations.Entity{}: 1, &imUserChatConfigs.Entity{}: 2, &messages.Entity{}: 1} {
		var n int64
		if err := db.Model(model).Count(&n).Error; err != nil || n != want {
			t.Fatalf("%T rows=%d err=%v", model, n, err)
		}
	}
}
