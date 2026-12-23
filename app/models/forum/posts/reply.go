package posts

import (
	"sync"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserStat"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
)

const topicSequenceLockShards = 256

var topicSequenceLocks [topicSequenceLockShards]sync.Mutex

func CreateTopicReply(entity *Entity, topicEntity topics.Entity) error {
	lock := &topicSequenceLocks[entity.TopicId%topicSequenceLockShards]
	lock.Lock()
	defer lock.Unlock()

	return dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		postNo, err := topics.ReservePostSequenceWithDB(tx, entity.TopicId)
		if err != nil {
			return err
		}
		entity.PostNo = postNo
		if err := CreateWithDB(tx, entity); err != nil {
			return err
		}
		if err := attachments.BindWithDB(tx, entity.UserId, entity.Id, entity.Attachments); err != nil {
			return err
		}
		if entity.ProcessStatus != 0 {
			return nil
		}
		if err := topicUserStat.IncrementUserPostWithDB(tx, topicEntity.Id, entity.UserId); err != nil {
			return err
		}
		activeUserIDs, err := topicUserStat.SyncTopicPostersWithDB(tx, topicEntity.Id)
		if err != nil {
			return err
		}
		posters := BuildPosters(topicEntity.UserId, activeUserIDs)
		return topics.IncrementPostFastWithDB(tx, topicEntity.Id, posters, entity.Id, entity.CreatedAt)
	})
}

func BuildPosters(authorID uint64, activeUserIDs []uint64) []topics.Poster {
	posters := make([]topics.Poster, 1, 1+len(activeUserIDs))
	posters[0].UserID = authorID
	for _, id := range activeUserIDs {
		if id != authorID {
			posters = append(posters, topics.Poster{UserID: id})
		}
	}
	return posters
}
