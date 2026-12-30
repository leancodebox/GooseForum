package pointservice

import (
	"github.com/leancodebox/GooseForum/app/models/forum/pointsRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/userPoints"
)

type PointsAction int

const (
	PointsActionUnknown PointsAction = iota
	PointsActionInit
	PointsActionTopicPublished
	PointsActionPostCreated
)

func (action PointsAction) Code() string {
	switch action {
	case PointsActionInit:
		return "init"
	case PointsActionTopicPublished:
		return "topic_published"
	case PointsActionPostCreated:
		return "post_created"
	default:
		return "unknown"
	}
}

func RewardPoints(userID, sourceID uint64, points int64, action PointsAction) error {
	return userPoints.Reward(pointsRecord.Entity{UserId: userID, Action: action.Code(), SourceID: &sourceID, PointsChange: points})
}

func InitUserPoints(userID uint64, points int64) error {
	return userPoints.Initialize(pointsRecord.Entity{UserId: userID, Action: PointsActionInit.Code(), PointsChange: points})
}
