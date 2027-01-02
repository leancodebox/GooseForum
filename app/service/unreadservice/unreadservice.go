package unreadservice

import (
	"context"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
)

const statusTTL = 2 * time.Minute

var messageCache = sharedcache.New[bool]("message-unread", cacheconfig.Current().UnreadStatus)

var notificationCache = sharedcache.NewGrouped[bool]("notification-unread", cacheconfig.Current().UnreadStatus)

func NotificationDot(ctx context.Context, userID uint64, categories []uint64, filter bool) (bool, error) {
	return notificationCache.GetOrLoad(ctx, audienceCacheKey(userID, categories, filter), statusTTL, func(context.Context) (bool, error) {
		return eventNotification.HasUnreadForAudience(userID, categories, filter)
	})
}

// ReconcileNotificationDot checks the database even if an instance missed a signal
// and still has a locally cached dot.
func ReconcileNotificationDot(userID uint64, categories []uint64, filter, known bool) (bool, error) {
	dot, err := eventNotification.HasUnreadForAudience(userID, categories, filter)
	if err != nil {
		return false, err
	}
	if dot != known {
		clearNotificationCaches(userID)
	}
	return dot != known, nil
}

type Status struct {
	Notifications bool `json:"notifications"`
	Messages      bool `json:"messages"`
}

func GetStatusForAudience(userID uint64, readableCategoryIDs []uint64, filterAudience bool) Status {
	if userID == 0 {
		return Status{}
	}
	status, err := ReadStatus(context.Background(), userID, readableCategoryIDs, filterAudience)
	if err != nil {
		slog.Error("load unread status", "err", err)
	}
	return status
}

func ReadStatus(ctx context.Context, userID uint64, categories []uint64, filter bool) (Status, error) {
	notifications, err := NotificationDot(ctx, userID, categories, filter)
	if err != nil {
		return Status{}, err
	}
	messages, err := MessageDot(ctx, userID)
	return Status{Notifications: notifications, Messages: messages}, err
}

func MessageDot(ctx context.Context, userID uint64) (bool, error) {
	return messageCache.GetOrLoad(ctx, strconv.FormatUint(userID, 10), statusTTL, func(context.Context) (bool, error) {
		return imUserChatConfigs.HasUnread(userID)
	})
}

func InvalidateMessages(userID uint64) {
	_ = messageCache.Delete(context.Background(), strconv.FormatUint(userID, 10))
	clientbroadcast.Record(clientbroadcast.User(userID), clientbroadcast.Messages)
}

func notificationPrefix(userID uint64) string {
	return strconv.FormatUint(userID, 10) + ":"
}

func audienceCacheKey(userID uint64, readableCategoryIDs []uint64, filterAudience bool) string {
	key := notificationPrefix(userID)
	if !filterAudience {
		return key + "all"
	}
	categoryIDs := append([]uint64(nil), readableCategoryIDs...)
	slices.Sort(categoryIDs)
	categoryIDs = slices.Compact(categoryIDs)
	var builder strings.Builder
	builder.WriteString(key)
	builder.WriteString("categories")
	for _, categoryID := range categoryIDs {
		if categoryID == 0 {
			continue
		}
		builder.WriteByte(':')
		builder.WriteString(strconv.FormatUint(categoryID, 10))
	}
	return builder.String()
}
