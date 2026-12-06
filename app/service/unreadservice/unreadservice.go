package unreadservice

import (
	"context"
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

var statusCache = sharedcache.New[Status]("unread-status", cacheconfig.Current().UnreadStatus)

var dotCache = sharedcache.New[bool]("notification-dot", cacheconfig.Current().UnreadStatus)

func NotificationDot(ctx context.Context, userID uint64, categories []uint64, filter bool) (bool, error) {
	return dotCache.GetOrLoad(ctx, audienceCacheKey(userID, categories, filter), statusTTL, func(context.Context) (bool, error) {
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
	Notifications          bool   `json:"notifications"`
	Messages               bool   `json:"messages"`
	LatestNotificationType string `json:"latestNotificationType,omitempty"`
}

func GetStatus(userID uint64) Status {
	if userID == 0 {
		return Status{}
	}
	value, err := statusCache.GetOrLoad(context.Background(), cacheKey(userID), statusTTL, func(context.Context) (Status, error) {
		return loadStatus(userID), nil
	})
	if err != nil {
		slog.Error("cache load failed", "cache", "statusCache", "err", err)
	}
	return value
}

func GetStatusForAudience(userID uint64, readableCategoryIDs []uint64, filterAudience bool) Status {
	if userID == 0 {
		return Status{}
	}
	value, err := statusCache.GetOrLoad(context.Background(), audienceCacheKey(userID, readableCategoryIDs, filterAudience), statusTTL, func(context.Context) (Status, error) {
		return loadStatusForAudience(userID, readableCategoryIDs, filterAudience), nil
	})
	if err != nil {
		slog.Error("cache load failed", "cache", "statusCache", "err", err)
	}
	return value
}

func Invalidate(userID uint64) {
	if userID == 0 {
		return
	}
	statusCache.Delete(context.Background(), cacheKey(userID))
	statusCache.DeletePrefix(context.Background(), cacheKey(userID)+":audience:")
}

func loadStatus(userID uint64) Status {
	latest := eventNotification.GetLastUnread(userID)
	return statusFromLatest(userID, latest)
}

func loadStatusForAudience(userID uint64, readableCategoryIDs []uint64, filterAudience bool) Status {
	latest := eventNotification.GetLastUnreadForAudience(userID, readableCategoryIDs, filterAudience)
	return statusFromLatest(userID, latest)
}

func statusFromLatest(userID uint64, latest eventNotification.Entity) Status {
	return Status{
		Notifications:          latest.Id != 0,
		Messages:               imUserChatConfigs.HasUnread(userID),
		LatestNotificationType: latest.EventType,
	}
}

func cacheKey(userID uint64) string {
	return "user:unread:status:" + strconv.FormatUint(userID, 10)
}

func audienceCacheKey(userID uint64, readableCategoryIDs []uint64, filterAudience bool) string {
	key := cacheKey(userID) + ":audience:"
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
