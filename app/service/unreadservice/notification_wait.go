package unreadservice

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
)

func init() {
	clientbroadcast.RegisterInvalidator(clientbroadcast.UserKind, clearNotificationCaches)
}

func InvalidateNotifications(userID uint64) { clientbroadcast.Publish(clientbroadcast.User(userID)) }

func clearNotificationCaches(userID uint64) {
	_ = notificationCache.DeletePrefix(context.Background(), notificationPrefix(userID))
}
