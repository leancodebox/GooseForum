package topicservice

import (
	"errors"

	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topicwrite"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"gorm.io/gorm"
)

func CanManageAnswers(account users.AccountState, topic *topics.Entity, access accesscontrol.Snapshot) bool {
	rights := discussionRights(account, topic, access, true)
	return rights.author || rights.manager
}

func ChangeQuestion(userID, topicID, postID uint64, action string) error {
	access, err := accesscontrol.Resolve(userID)
	if err != nil {
		return err
	}
	account, err := users.GetAccountState(userID)
	if err != nil {
		return err
	}
	err = topicwrite.ChangeAnswer(userID, topicID, postID, action, func(topic *topics.Entity) error {
		if !access.CanReadCategory(topic.MainCategoryId) || !topic.IsPublished() {
			return gorm.ErrRecordNotFound
		}
		if !CanManageAnswers(account, topic, access) {
			return ErrDiscussionDenied
		}
		return nil
	})
	if errors.Is(err, topicwrite.ErrNotQuestion) {
		return ErrDiscussionDenied
	}
	if err == nil {
		hotdataserve.ClearTopicListCache()
	}
	return err
}
