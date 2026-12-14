package unreadservice

import (
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
)

func TestAudienceStatusCacheSeparatesReadableCategorySets(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&topics.Entity{}, &eventNotification.Entity{}, &imUserChatConfigs.Entity{}); err != nil {
		t.Fatalf("migrate unread audience tables: %v", err)
	}
	const userID uint64 = 976001
	const topicID uint64 = 976002
	const readableCategoryID uint64 = 976003
	const otherCategoryID uint64 = 976004
	conn.Where("user_id = ?", userID).Delete(&eventNotification.Entity{})
	conn.Unscoped().Delete(&topics.Entity{}, topicID)
	clearNotificationCaches(userID)
	if err := conn.Create(&topics.Entity{Id: topicID, Title: "Audience notification", Status: 1, MainCategoryId: readableCategoryID, CategoryIds: []uint64{readableCategoryID}}).Error; err != nil {
		t.Fatalf("create notification topic: %v", err)
	}
	if err := conn.Create(&eventNotification.Entity{UserId: userID, TopicId: topicID, EventType: eventNotification.EventTypeComment}).Error; err != nil {
		t.Fatalf("create notification: %v", err)
	}

	if got := GetStatusForAudience(userID, []uint64{otherCategoryID}, true); got.Notifications {
		t.Fatalf("unread status for unrelated category = %+v", got)
	}
	if got := GetStatusForAudience(userID, []uint64{readableCategoryID}, true); !got.Notifications {
		t.Fatalf("unread status for readable category = %+v", got)
	}
	if left, right := audienceCacheKey(userID, []uint64{2, 1, 2}, true), audienceCacheKey(userID, []uint64{1, 2}, true); left != right {
		t.Fatalf("equivalent audience keys differ: %q != %q", left, right)
	}
	if err := conn.Where("user_id = ?", userID).Delete(&eventNotification.Entity{}).Error; err != nil {
		t.Fatalf("delete notification: %v", err)
	}
	if got := GetStatusForAudience(userID, []uint64{readableCategoryID}, true); !got.Notifications {
		t.Fatal("expected cached notification before invalidation")
	}
	InvalidateNotifications(userID)
	if got := GetStatusForAudience(userID, []uint64{readableCategoryID}, true); got.Notifications {
		t.Fatal("audience status remained cached after invalidation")
	}
}

func TestIndependentUnreadCaches(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&eventNotification.Entity{}, &imUserChatConfigs.Entity{}); err != nil {
		t.Fatal(err)
	}
	const id uint64 = 976098
	reset := func() {
		db.Where("user_id = ?", id).Delete(&eventNotification.Entity{})
		db.Where("user_id = ?", id).Delete(&imUserChatConfigs.Entity{})
		clearNotificationCaches(id)
		InvalidateMessages(id)
	}
	reset()
	t.Cleanup(reset)
	if got := GetStatusForAudience(id, nil, false); got != (Status{}) {
		t.Fatalf("initial status: %+v", got)
	}
	if err := db.Create(&imUserChatConfigs.Entity{UserId: id, ConvId: id, UnreadCount: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := eventNotification.Create(&eventNotification.Entity{UserId: id, EventType: eventNotification.EventTypeFollow}); err != nil {
		t.Fatal(err)
	}
	InvalidateNotifications(id)
	if got := GetStatusForAudience(id, nil, false); !got.Notifications || got.Messages {
		t.Fatalf("notification invalidation: %+v", got)
	}
	if got := GetStatusForAudience(id, []uint64{1}, true); got.Messages {
		t.Fatal("message cache should be shared across audiences")
	}
	if err := eventNotification.MarkAllAsRead(id); err != nil {
		t.Fatal(err)
	}
	InvalidateMessages(id)
	if got := GetStatusForAudience(id, nil, false); !got.Notifications || !got.Messages {
		t.Fatalf("message invalidation: %+v", got)
	}
}

func TestNotificationWaitersOnlyWakeRecipientTabs(t *testing.T) {
	first, closeFirst := clientbroadcast.Subscribe(clientbroadcast.User(90001))
	second, closeSecond := clientbroadcast.Subscribe(clientbroadcast.User(90001))
	defer closeSecond()
	other, closeOther := clientbroadcast.Subscribe(clientbroadcast.User(90002))
	defer closeOther()
	InvalidateNotifications(90001)
	for _, tab := range []<-chan struct{}{first, second} {
		select {
		case <-tab:
		default:
			t.Fatal("recipient tab was not notified")
		}
	}
	closeFirst()
	InvalidateNotifications(90001)
	for _, tab := range []<-chan struct{}{first, other} {
		select {
		case <-tab:
			t.Fatal("inactive or unrelated tab was notified")
		default:
		}
	}
}

func TestReconcileNotificationDotAfterMissedSignal(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&eventNotification.Entity{}); err != nil {
		t.Fatal(err)
	}
	const id uint64 = 976099
	db.Where("user_id = ?", id).Delete(&eventNotification.Entity{})
	clearNotificationCaches(id)
	t.Cleanup(func() {
		db.Where("user_id = ?", id).Delete(&eventNotification.Entity{})
		clearNotificationCaches(id)
	})
	for _, want := range []bool{true, false} {
		known, err := NotificationDot(t.Context(), id, nil, false)
		if err != nil || known == want {
			t.Fatalf("initial dot %v, error %v", known, err)
		}
		if want {
			err = eventNotification.Create(&eventNotification.Entity{UserId: id, EventType: eventNotification.EventTypeFollow})
		} else {
			err = eventNotification.MarkAllAsRead(id)
		}
		if err != nil {
			t.Fatal(err)
		}
		// B updated the shared DB, but A never received the broadcast.
		changed, err := ReconcileNotificationDot(id, nil, false, known)
		if err != nil || !changed {
			t.Fatalf("reconcile changed=%v error=%v", changed, err)
		}
		got, err := NotificationDot(t.Context(), id, nil, false)
		if err != nil || got != want {
			t.Fatalf("recovered dot %v, error %v", got, err)
		}
	}
}
