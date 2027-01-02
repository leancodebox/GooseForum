package imUserChatConfigs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

const conversationAccessTTL = 2 * time.Minute

var conversationAccessCache = sharedcache.NewFenced[bool]("conversation-access", cacheconfig.Current().ConversationAccess)

func CanAccessConversation(userId, convId uint64) bool {
	if userId == 0 || convId == 0 {
		return false
	}
	load := func(ctx context.Context) (bool, error) {
		var entity Entity
		result := builder().WithContext(ctx).Select("id").Where("user_id = ? AND conv_id = ? AND is_deleted = 0", userId, convId).Limit(1).Find(&entity)
		return result.RowsAffected > 0, result.Error
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var value bool
	var err error
	if sharedcache.SingleInstance() {
		value, err = conversationAccessCache.GetOrLoad(ctx, conversationAccessCacheKey(userId, convId), conversationAccessTTL, load)
	} else {
		value, err = load(ctx)
	}
	if err != nil {
		slog.Error("read conversation access", "err", err)
		return false
	}
	return value
}

func InvalidateConversationAccess(userId, convId uint64) {
	if userId == 0 || convId == 0 {
		return
	}
	if sharedcache.SingleInstance() {
		conversationAccessCache.Delete(context.Background(), conversationAccessCacheKey(userId, convId))
	}
}

func conversationAccessCacheKey(userId, convId uint64) string {
	return fmt.Sprintf("chat:conversation:access:%d:%d", userId, convId)
}

func GetUserConfigs(userId uint64) []Entity {
	var entities []Entity
	builder().Where("user_id = ? AND is_deleted = 0", userId).
		Order("updated_at DESC").
		Order("id DESC").
		Find(&entities)
	return entities
}

func HasUnread(userId uint64) (bool, error) {
	var one int
	result := builder().Select("1").
		Where("user_id = ? AND is_deleted = 0 AND unread_count > 0", userId).
		Limit(1).Scan(&one)
	return one != 0, result.Error
}
