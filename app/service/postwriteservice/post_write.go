package postwriteservice

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/contentmoderationservice"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/fileusageservice"
	"github.com/leancodebox/GooseForum/app/service/mentionservice"
	"github.com/leancodebox/GooseForum/app/service/postservice"
	"github.com/leancodebox/GooseForum/app/service/topicaccessservice"
	"github.com/leancodebox/GooseForum/app/service/topicunseenservice"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
)

var (
	ErrPostNotFound      = errors.New("post not found")
	ErrTopicUnavailable  = errors.New("topic unavailable")
	ErrParentPostMissing = errors.New("parent post missing")
	ErrOwnerMismatch     = errors.New("post owner mismatch")
	ErrVersionConflict   = errors.New("post version conflict")
)

type CreateInput struct {
	AttachmentIDs      *[]uint64
	AgentSource        *string
	ClientRequestID    *string
	RequestFingerprint string
	SourceVersion      uint8
	UserID             uint64
	TopicID            uint64
	Content            string
	ReplyToPostID      uint64
}

func Create(input CreateInput) (posts.Entity, error) {
	if input.AttachmentIDs != nil && len(*input.AttachmentIDs) > 0 {
		return posts.Entity{}, &trustlevelservice.PolicyError{Status: 400, Code: "common.request.invalidParams"}
	}
	topic := topics.GetSimple(input.TopicID)
	if err := authorizePublishedTopic(input.UserID, topic, accesscontrol.CapabilityReply); err != nil {
		return posts.Entity{}, ErrTopicUnavailable
	}
	if topic.DiscussionState != topics.DiscussionOpen {
		return posts.Entity{}, topics.ErrDiscussionClosed
	}
	var parent posts.Entity
	if input.ReplyToPostID > 0 {
		parent = posts.Get(input.ReplyToPostID)
		if parent.Id == 0 || parent.TopicId != input.TopicID {
			return posts.Entity{}, ErrParentPostMissing
		}
		if input.AgentSource != nil && (parent.ProcessStatus != 0 || parent.DeletedAt.Valid) {
			return posts.Entity{}, ErrParentPostMissing
		}
	}

	content, err := mentionservice.Normalize(input.Content, input.SourceVersion, true)
	if err != nil {
		return posts.Entity{}, err
	}
	input.Content = content
	analysis, err := trustlevelservice.AnalyzePost(input.UserID, content, input.SourceVersion, true)
	if err != nil {
		return posts.Entity{}, err
	}
	post := posts.Entity{
		AgentSource: input.AgentSource, ClientRequestID: input.ClientRequestID, RequestFingerprint: input.RequestFingerprint,
		TopicId: input.TopicID, Content: input.Content, RenderedHTML: analysis.RenderedHTML,
		RenderedVersion: markdown2html.GetPostVersion(), UserId: input.UserID, ReplyToPostId: input.ReplyToPostID,
		SourceVersion: input.SourceVersion,
	}
	if err := postservice.CreateTopicPost(&post, topic); err != nil {
		return posts.Entity{}, err
	}
	if err := topicunseenservice.MarkVisited(input.UserID, topic.Id, post.Id, time.Now()); err != nil {
		slog.Warn("mark created post visited failed", "userId", input.UserID, "topicId", topic.Id, "postId", post.Id, "error", err)
	}
	if len(analysis.ImageURLs) > 0 {
		fileusageservice.ReplacePostImages(post.Id, input.UserID, analysis.ImageURLs)
	}
	if post.ProcessStatus == 0 {
		eventhandlers.PublishVisiblePost(topic, post, parent.UserId)
	}
	enqueueReview(post.Id, post.ModerationVersion, post.ModerationStatus)
	return post, nil
}

type UpdateInput struct {
	AttachmentIDs   *[]uint64
	ExpectedVersion *uint64
	SourceVersion   uint8
	UserID          uint64
	PostID          uint64
	Content         string
}

func Update(input UpdateInput) (posts.Entity, error) {
	if input.AttachmentIDs != nil && len(*input.AttachmentIDs) > 0 {
		return posts.Entity{}, &trustlevelservice.PolicyError{Status: 400, Code: "common.request.invalidParams"}
	}
	post := posts.Get(input.PostID)
	if post.Id == 0 || post.PostNo <= 1 {
		return posts.Entity{}, ErrPostNotFound
	}
	topic := topics.GetSimple(post.TopicId)
	if err := authorizePublishedTopic(input.UserID, topic, accesscontrol.CapabilityRead); err != nil {
		return posts.Entity{}, ErrTopicUnavailable
	}
	if post.UserId != input.UserID {
		return posts.Entity{}, ErrOwnerMismatch
	}

	if topic.DiscussionState != topics.DiscussionOpen {
		return posts.Entity{}, topics.ErrDiscussionClosed
	}

	expectedVersion := post.ModerationVersion
	if input.ExpectedVersion != nil && *input.ExpectedVersion != expectedVersion {
		return posts.Entity{}, ErrVersionConflict
	}
	content, err := mentionservice.Normalize(input.Content, input.SourceVersion, true)
	if err != nil {
		return posts.Entity{}, err
	}
	input.Content = content
	if err := mentionservice.PreserveLegacyMentions(&post, input.SourceVersion, post.WasPublished()); err != nil {
		return posts.Entity{}, err
	}
	analysis, err := trustlevelservice.AnalyzePost(input.UserID, content, input.SourceVersion, false)
	if err != nil {
		return posts.Entity{}, err
	}
	post.SourceVersion = input.SourceVersion
	wasPublished := post.WasPublished()
	wasVisible := post.ProcessStatus == 0
	post.Content = input.Content
	post.RenderedHTML = analysis.RenderedHTML
	post.RenderedVersion = markdown2html.GetPostVersion()
	contentmoderationservice.PreparePost(&post)
	if err := posts.SaveReviewedWithRevision(&post, expectedVersion); err != nil {
		return posts.Entity{}, err
	}
	fileusageservice.ReplacePostImages(post.Id, input.UserID, analysis.ImageURLs)
	firstVisiblePost := eventhandlers.ShouldPublishVisiblePost(topic, post, wasPublished)
	if wasVisible != (post.ProcessStatus == 0) {
		postservice.SyncTopicPostStats(topic, post, post.ProcessStatus != 0)
		if !firstVisiblePost {
			hotdataserve.ClearTopicListCache()
		}
		if firstVisiblePost {
			eventhandlers.PublishVisiblePost(topic, post)
		}
	}
	enqueueReview(post.Id, post.ModerationVersion, post.ModerationStatus)
	mentionservice.Notify(topic, post)
	eventbus.Publish(context.Background(), &eventhandlers.PostUpdatedEvent{TopicID: topic.Id})
	return post, nil
}

func authorizePublishedTopic(userID uint64, topic topics.Entity, required accesscontrol.Capability) error {
	if err := topicaccessservice.AuthorizePublished(userID, topic, required); err != nil {
		if errors.Is(err, topicaccessservice.ErrUnavailable) {
			return ErrTopicUnavailable
		}
		return err
	}
	return nil
}

func enqueueReview(id, version uint64, status string) {
	if status == "pending" {
		eventbus.Publish(context.Background(), &eventhandlers.ContentReviewRequestedEvent{ID: id, Version: version})
	}
}
