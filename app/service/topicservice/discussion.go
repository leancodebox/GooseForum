package topicservice

import (
	"errors"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"gorm.io/gorm"
)

type DiscussionPermissions struct {
	CanManageAnswers      bool `json:"canManageAnswers,omitempty"`
	CanCloseDiscussion    bool `json:"canCloseDiscussion"`
	CanReopenDiscussion   bool `json:"canReopenDiscussion"`
	CanTakeOverDiscussion bool `json:"canTakeOverDiscussion"`
	ManagerClose          bool `json:"managerClose,omitempty"`
}

type discussionAccess struct {
	manager, author, canReply bool
}

func discussionRights(account users.AccountState, topic *topics.Entity, access accesscontrol.Snapshot, authorCloseEnabled bool) discussionAccess {
	if account.Id == 0 || !topic.IsPublished() || account.EffectiveRestriction(time.Now()) != users.RestrictionNormal {
		return discussionAccess{}
	}
	needsVerification := account.IsActivated == users.ActivationPending && (account.RequiresEmailVerification || hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification)
	canReply := access.CanReplyCategory(topic.MainCategoryId) && !needsVerification
	return discussionAccess{
		manager:  access.CanManageCategory(topic.MainCategoryId),
		author:   topic.UserId == account.Id && canReply && authorCloseEnabled,
		canReply: canReply,
	}
}

func DiscussionCapabilities(account users.AccountState, topic *topics.Entity, access accesscontrol.Snapshot) (DiscussionPermissions, bool) {
	enabled := account.Id != 0 && account.Id == topic.UserId && hotdataserve.GetPostingSettingsConfigCache().Discussion.AllowAuthorClose
	a := discussionRights(account, topic, access, enabled)
	state := topic.DiscussionState
	return DiscussionPermissions{
		CanManageAnswers:      a.manager || a.canReply && topic.UserId == account.Id,
		CanCloseDiscussion:    state == topics.DiscussionOpen && (a.author || a.manager),
		CanReopenDiscussion:   state != topics.DiscussionOpen && (a.manager || a.author && state == topics.DiscussionClosedByAuthor),
		CanTakeOverDiscussion: a.manager && state == topics.DiscussionClosedByAuthor,
		ManagerClose:          a.manager && state == topics.DiscussionOpen,
	}, a.canReply && state == topics.DiscussionOpen
}

var ErrDiscussionDenied = errors.New("discussion action denied")

func (a discussionAccess) transition(state topics.DiscussionState, action string) (topics.DiscussionState, string, error) {
	switch action {
	case "close":
		if a.manager || a.author && (state == topics.DiscussionOpen || state == topics.DiscussionClosedByAuthor) {
			if state != topics.DiscussionOpen {
				return state, "", nil
			}
			if a.manager {
				return topics.DiscussionClosedByManager, "topicDiscussionClosed", nil
			}
			return topics.DiscussionClosedByAuthor, "topicDiscussionClosed", nil
		}
	case "reopen":
		if a.manager || a.author && (state == topics.DiscussionOpen || state == topics.DiscussionClosedByAuthor) {
			return topics.DiscussionOpen, "topicDiscussionReopened", nil
		}
	case "takeOver":
		if a.manager && state != topics.DiscussionOpen {
			return topics.DiscussionClosedByManager, "topicDiscussionTakenOver", nil
		}
	}
	return state, "", ErrDiscussionDenied
}

func ChangeDiscussion(userID, topicID uint64, action string) error {
	topic, err := topics.GetDiscussionTopic(topicID)
	if err != nil {
		return err
	}
	if !topic.IsPublished() {
		return gorm.ErrRecordNotFound
	}
	access, err := accesscontrol.Resolve(userID)
	if err != nil {
		return err
	}
	if !access.CanReadCategory(topic.MainCategoryId) {
		return gorm.ErrRecordNotFound
	}
	// Read the policy at submission time even if another instance served the settings update.
	enabled := userID == topic.UserId && pageConfig.GetPostingSettingsConfig(pageConfig.PostingContent{}).Discussion.AllowAuthorClose
	account, err := users.GetAccountState(userID)
	if err != nil {
		return err
	}
	rights := discussionRights(account, &topic, access, enabled)
	next, event, err := rights.transition(topic.DiscussionState, action)
	if err != nil || next == topic.DiscussionState {
		return err
	}
	err = dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
		changed, err := topics.ChangeDiscussionWithDB(tx, topic, next)
		if err != nil {
			return err
		}
		if !changed {
			return ErrVersionConflict
		}
		if next != topics.DiscussionOpen {
			if err := topictimers.Cancel(tx, topicID); err != nil {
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
	if err == nil {
		hotdataserve.ClearTopicListCache()
	}
	return err
}
