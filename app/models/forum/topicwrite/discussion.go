package topicwrite

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"gorm.io/gorm"
)

func ChangeDiscussion(topic topics.Entity, next topics.DiscussionState, userID uint64, event string) error {
	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		changed, err := topics.ChangeDiscussionWithDB(tx, topic, next)
		if err != nil {
			return err
		}
		if !changed {
			return ErrVersionConflict
		}
		if next != topics.DiscussionOpen {
			if err := topictimers.Cancel(tx, topic.Id); err != nil {
				return err
			}
		}
		return moderationLog.CreateWithDB(tx, &moderationLog.Entity{
			ActorUserId: userID, Action: event, SubjectType: moderationLog.SubjectTopic, SubjectId: topic.Id,
			Payload: moderationLog.Payload{MessageCode: event, Params: map[string]any{
				"topicId": topic.Id, "title": topic.Title, "from": topic.DiscussionState, "to": next,
			}},
		})
	})
}
