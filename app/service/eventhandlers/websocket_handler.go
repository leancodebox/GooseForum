package eventhandlers

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/websocket"
	"github.com/leancodebox/GooseForum/app/service/wsservice"
)

// handleWebSocketCommentCreated 评论创建后推送给订阅了该 topic 的 WebSocket 连接
func handleWebSocketCommentCreated(ctx context.Context, event *CommentCreatedEvent) error {
	if event == nil {
		return nil
	}

	topic := topics.GetSimple(event.TopicId)
	if topic.Id == 0 {
		return nil
	}

	commenter := userNotifyPayload(event.UserId)

	msg := wsmodel.WSMessage{
		Type: "comment_notification",
		User: wsmodel.User{
			ID:          commenter.ID,
			Username:    commenter.Username,
			Nickname:    commenter.Nickname,
			DisplayName: commenter.DisplayName,
			AvatarURL:   commenter.AvatarURL,
			URL:         commenter.URL,
		},
		ContentPreview: TakeUpTo64Chars(event.Content),
		Topic: wsmodel.Topic{
			ID:    int64(topic.Id),
			Title: topic.Title,
			URL:   urlconfig.PostDetail(topic.Id),
		},
		Timestamp: time.Now().Unix(),
	}

	// 所有连接 UserID 都是 0，excludeUserID 传评论者 ID 不会命中任何连接，
	// 所以所有订阅者都会收到通知。
	wsservice.WSHub.BroadcastToTopic(int64(topic.Id), msg, event.UserId)

	return nil
}