package unreadservice

import (
	"context"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
)

func InvalidateNotifications(userID uint64) {
	clearNotificationCaches(userID)
	clientbroadcast.Record(clientbroadcast.User(userID), clientbroadcast.Notifications)
}

func clearNotificationCaches(userID uint64) {
	_ = notificationCache.DeletePrefix(context.Background(), notificationPrefix(userID))
}
