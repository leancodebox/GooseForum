package eventhandlers

import (
	"context"

	"github.com/leancodebox/GooseForum/app/service/pointservice"
)

// handlePointTopicPublished 发帖获得积分
func handlePointTopicPublished(ctx context.Context, event *TopicPublishedEvent) error {
	topicID, userID, _ := event.Subject()
	if userID == 0 {
		return nil
	}
	return pointservice.RewardPoints(userID, topicID, 10, pointservice.PointsActionTopicPublished)
}

// handlePointCommentCreated 评论获得积分
func handlePointCommentCreated(ctx context.Context, event *CommentCreatedEvent) error {
	return pointservice.RewardPoints(event.UserId, event.PostId, 2, pointservice.PointsActionPostCreated)
}
