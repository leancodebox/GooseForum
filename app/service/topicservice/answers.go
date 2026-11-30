package topicservice

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	err = dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		topic, err := solutions.LockTopic(tx, topicID)
		if err != nil {
			return err
		}
		if !access.CanReadCategory(topic.MainCategoryId) || !topic.IsPublished() {
			return gorm.ErrRecordNotFound
		}
		if !CanManageAnswers(account, &topic, access) {
			return ErrDiscussionDenied
		}
		var main category.Entity
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&main, topic.MainCategoryId).Error; err != nil {
			return err
		}
		if !main.IsQuestion() {
			return ErrDiscussionDenied
		}
		switch action {
		case "accept":
			days := main.AutoCloseDays
			if topic.DiscussionState != topics.DiscussionOpen {
				days = 0
			}
			return solutions.Accept(tx, topicID, userID, postID, days)
		case "revoke":
			return solutions.RemovePost(tx, topicID, postID)
		default:
			return ErrDiscussionDenied
		}
	})
	if err == nil {
		hotdataserve.ClearTopicListCache()
	}
	return err
}
