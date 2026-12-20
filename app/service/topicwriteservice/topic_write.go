package topicwriteservice

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/attachmentservice"
	"github.com/leancodebox/GooseForum/app/service/contentmoderationservice"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/fileusageservice"
	"github.com/leancodebox/GooseForum/app/service/mentionservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
	"github.com/leancodebox/GooseForum/app/service/topicunseenservice"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

var (
	ErrTopicNotFound    = errors.New("topic not found")
	ErrOwnerMismatch    = errors.New("topic owner mismatch")
	ErrPermissionDenied = errors.New("topic write permission denied")
	ErrVersionConflict  = errors.New("topic version conflict")
)

type WriteInput struct {
	AttachmentIDs      *[]uint64
	ExpectedVersion    *uint64
	AgentSource        *string
	ClientRequestID    *string
	RequestFingerprint string
	SourceVersion      uint8
	UserID             uint64
	TopicID            uint64
	Title              string
	Content            string
	CategoryIDs        []uint64
	Status             int8
}

type WriteResult struct {
	Version          uint64
	Content          string
	SourceVersion    uint8
	ID               uint64
	ModerationStatus string
	TopicStatus      int8
}

type writeState struct {
	policy              *trustlevelservice.UserPolicy
	topic               topics.Entity
	firstPost           posts.Entity
	isNew               bool
	firstPublication    bool
	keepExcerpt         bool
	summaryText         string
	wasPublished        bool
	wasCounted          bool
	previousCategoryIDs []uint64
	expectedVersion     uint64
	imageURLs           []string
}

func Write(input WriteInput) (WriteResult, error) {
	state, err := loadWriteState(input)
	if err != nil {
		return WriteResult{}, err
	}
	categoryIDs, err := prepareWrite(state, input)
	if err != nil {
		return WriteResult{}, err
	}
	state.firstPost.Attachments, err = attachmentservice.Prepare(input.UserID, state.firstPost.Id, state.firstPost.Attachments, input.AttachmentIDs)
	if err != nil {
		return WriteResult{}, err
	}
	if err := persistWrite(state, categoryIDs); err != nil {
		return WriteResult{}, err
	}
	runWriteSideEffects(state, input.UserID)
	return WriteResult{
		Version: state.topic.ModerationVersion,
		Content: state.firstPost.Content, SourceVersion: state.firstPost.SourceVersion,
		ID: state.topic.Id, ModerationStatus: state.topic.ModerationStatus, TopicStatus: state.topic.Status,
	}, nil
}

func loadWriteState(input WriteInput) (*writeState, error) {
	state := &writeState{isNew: input.TopicID == 0, firstPublication: true}
	if !state.isNew {
		state.topic = topics.Get(input.TopicID)
		if state.topic.Id == 0 {
			return nil, ErrTopicNotFound
		}
		if state.topic.UserId != input.UserID {
			return nil, ErrOwnerMismatch
		}
		state.firstPublication = state.topic.PublishedAt == nil
		state.expectedVersion = state.topic.ModerationVersion
		if input.ExpectedVersion != nil && *input.ExpectedVersion != state.expectedVersion {
			return nil, ErrVersionConflict
		}
		state.wasPublished = state.topic.IsPublished()
		state.wasCounted = state.wasPublished
		state.previousCategoryIDs = append([]uint64(nil), state.topic.CategoryIds...)
		state.firstPost = posts.Get(state.topic.FirstPostId)
		if state.firstPost.Id == 0 {
			state.firstPost, _ = posts.GetByTopicPostNoAtOrAfter(state.topic.Id, 1)
		}
		if state.firstPost.Id == 0 {
			return nil, ErrTopicNotFound
		}
	} else {
		policy, err := trustlevelservice.ResolvePolicy(input.UserID)
		if err != nil {
			return nil, err
		}
		state.policy = &policy
		if err := policy.ValidateNewTopic(); err != nil {
			return nil, err
		}
		state.topic.UserId = input.UserID
	}
	return state, nil
}

func prepareWrite(state *writeState, input WriteInput) ([]uint64, error) {
	if state.policy == nil && input.Status == 1 {
		policy, err := trustlevelservice.ResolvePolicy(input.UserID)
		if err != nil {
			return nil, err
		}
		state.policy = &policy
	}
	if !state.isNew && !state.wasPublished && input.Status == 1 {
		if err := state.policy.ValidatePostAge(); err != nil {
			return nil, err
		}
	}
	content, normalizeErr := mentionservice.Normalize(input.Content, input.SourceVersion, input.Status == 1)
	if normalizeErr != nil {
		return nil, normalizeErr
	}
	input.Content = content
	categoryIDs, err := authorizeCategories(input.UserID, &state.topic, input.CategoryIDs, state.isNew, !state.wasPublished && input.Status == 1)
	if err != nil {
		return nil, errors.Join(ErrPermissionDenied, err)
	}
	var analysis markdown2html.ContentAnalysis
	if state.policy != nil {
		analysis, err = state.policy.AnalyzeTopic(input.Content, input.SourceVersion, input.Status == 1)
		if err != nil {
			return nil, err
		}
	} else {
		analysis = markdown2html.AnalyzeTopicContentVersion(input.Content, 200, input.SourceVersion, true)
	}
	state.imageURLs = analysis.ImageURLs
	state.summaryText = analysis.PlainText
	state.keepExcerpt = state.wasPublished && !state.firstPublication && state.topic.ModerationStatus != "pending" &&
		state.firstPost.Content == input.Content && state.firstPost.SourceVersion == input.SourceVersion
	state.topic.CategoryIds = categoryIDs
	state.topic.Status = input.Status
	state.topic.Title = input.Title
	state.topic.FirstImageURL = analysis.FirstImageURL

	if state.isNew {
		state.topic.Posters = []topics.Poster{{UserID: input.UserID}}
		state.firstPost = posts.Entity{
			AgentSource: input.AgentSource, ClientRequestID: input.ClientRequestID, RequestFingerprint: input.RequestFingerprint,
			UserId: input.UserID, Content: input.Content,
			RenderedVersion: markdown2html.GetPostVersion(),
			RenderedHTML:    analysis.RenderedHTML,
		}
	} else {
		wasEverPublished := state.topic.PublishedAt != nil || state.wasPublished
		if err := mentionservice.PreserveLegacyMentions(&state.firstPost, input.SourceVersion, wasEverPublished); err != nil {
			return nil, err
		}
		state.firstPost.Content = input.Content
		state.firstPost.RenderedHTML = analysis.RenderedHTML
		state.firstPost.RenderedVersion = markdown2html.GetPostVersion()
	}
	state.firstPost.SourceVersion = input.SourceVersion
	contentmoderationservice.PrepareTopicWithAnalysis(&state.topic, &state.firstPost, analysis)
	return categoryIDs, nil
}

func persistWrite(state *writeState, categoryIDs []uint64) error {
	write := topicservice.FirstPostWrite{
		Topic: &state.topic, FirstPost: &state.firstPost, CategoryIDs: categoryIDs, Create: state.isNew,
	}
	if !state.isNew {
		write.ExpectedVersion = &state.expectedVersion
	}
	return topicservice.SaveTopicAndFirstPost(write)
}

func runWriteSideEffects(state *writeState, userID uint64) {
	if !state.isNew || len(state.imageURLs) > 0 {
		fileusageservice.ReplaceTopicImages(state.topic.Id, userID, state.imageURLs)
	}
	if state.isNew {
		userservice.InvalidateUserPublicProfileCache(userID)
	}
	hotdataserve.ClearTopicWriteCaches(categoryCountsChanged(state.wasCounted, state.previousCategoryIDs, state.topic))
	eventhandlers.PublishTopicReviewResult(&state.topic, &state.firstPost, state.firstPublication, state.keepExcerpt, &state.summaryText)
	if state.isNew {
		if err := topicunseenservice.MarkVisited(userID, state.topic.Id, state.firstPost.Id, time.Now()); err != nil {
			slog.Warn("mark created topic visited failed", "userId", userID, "topicId", state.topic.Id, "error", err)
		}
	}
	enqueueReview(state.topic.Id, state.topic.ModerationVersion, state.topic.ModerationStatus, state.keepExcerpt)
}

func UpdateStatus(userID, topicID uint64, nextStatus int8) error {
	topic := topics.Get(topicID)
	if topic.Id == 0 {
		return ErrTopicNotFound
	}
	if topic.UserId != userID {
		return ErrOwnerMismatch
	}
	publishing := topic.Status != 1 && nextStatus == 1
	if _, err := authorizeCategories(userID, &topic, topic.CategoryIds, false, publishing); err != nil {
		return errors.Join(ErrPermissionDenied, err)
	}
	if topic.Status == nextStatus && !(nextStatus == 0 && topic.ModerationStatus == "pending") {
		return nil
	}
	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 {
		return ErrTopicNotFound
	}
	firstPublication := topic.PublishedAt == nil
	var analysis markdown2html.ContentAnalysis
	if nextStatus == 1 {
		policy, err := trustlevelservice.ResolvePolicy(userID)
		if err != nil {
			return err
		}
		if publishing {
			if err := policy.ValidatePostAge(); err != nil {
				return err
			}
		}
		analysis, err = policy.AnalyzeTopic(firstPost.Content, firstPost.SourceVersion, true)
		if err != nil {
			return err
		}
	} else {
		analysis = markdown2html.AnalyzeTopicContentVersion(firstPost.Content, 200, firstPost.SourceVersion, true)
	}
	wasCounted := topic.IsPublished()
	expectedVersion := topic.ModerationVersion
	topic.Status = nextStatus
	contentmoderationservice.PrepareTopicWithAnalysis(&topic, &firstPost, analysis)
	if err := topicservice.SaveTopicAndFirstPost(topicservice.FirstPostWrite{
		Topic: &topic, FirstPost: &firstPost, CategoryIDs: topic.CategoryIds, ExpectedVersion: &expectedVersion,
	}); err != nil {
		return err
	}
	hotdataserve.ClearTopicWriteCaches(wasCounted != topic.IsPublished())
	eventhandlers.PublishTopicReviewResult(&topic, &firstPost, firstPublication, false, &analysis.PlainText)
	enqueueReview(topic.Id, topic.ModerationVersion, topic.ModerationStatus, false)
	return nil
}

func authorizeCategories(userID uint64, topic *topics.Entity, next []uint64, newTopic, publishing bool) ([]uint64, error) {
	actor, err := accesscontrol.Resolve(userID)
	if err != nil {
		return nil, err
	}
	everyone, err := accesscontrol.Resolve(0)
	if err != nil {
		return nil, err
	}
	categoryIDs, err := accesscontrol.ValidateTopicCategoryWrite(actor, everyone, accesscontrol.TopicCategoryWrite{
		Current: topic.CategoryIds, Next: next, Publishing: publishing, NewTopic: newTopic,
	})
	if err != nil {
		return nil, err
	}
	if !category.AllExist(categoryIDs) {
		return nil, accesscontrol.ErrCategoryPermissionDenied
	}
	return categoryIDs, nil
}

func categoryCountsChanged(wasCounted bool, previousCategoryIDs []uint64, topic topics.Entity) bool {
	isCounted := topic.IsPublished()
	return wasCounted != isCounted || (isCounted && !slices.Equal(previousCategoryIDs, topic.CategoryIds))
}

func enqueueReview(id, version uint64, status string, keepExcerpt bool) {
	if status == "pending" {
		eventbus.Publish(context.Background(), &eventhandlers.ContentReviewRequestedEvent{Topic: true, ID: id, Version: version, KeepExcerpt: keepExcerpt})
	}
}
