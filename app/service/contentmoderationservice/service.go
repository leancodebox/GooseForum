package contentmoderationservice

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/service/oneboxservice"
	"github.com/leancodebox/GooseForum/app/service/sensitivewordservice"
)

// ReviewTopic evaluates a worker snapshot. Persist it only if the queued
// content version is still current.
func ReviewTopic(ctx context.Context, topic *topics.Entity, post *posts.Entity) error {
	_, err := ReviewTopicText(ctx, topic, post)
	return err
}

// ReviewTopicText returns the readable text after any moderation replacements.
func ReviewTopicText(ctx context.Context, topic *topics.Entity, post *posts.Entity) (string, error) {
	config, err := sensitivewordservice.ReviewConfig()
	if err != nil {
		return "", err
	}
	review := topic.Status == 1 && config.Enabled
	var title, body sensitivewordservice.Result
	if review {
		results, err := sensitivewordservice.CheckItems(ctx, config, sensitivewordservice.Item{Key: "title", Text: topic.Title}, sensitivewordservice.Item{Key: "body", Text: post.Content})
		if err != nil {
			return "", err
		}
		title, body = results["title"], results["body"]
	}
	previouslyRejected := post.ModerationStatus == "rejected" || post.ModerationStatus == "pending" || post.ModerationStatus == "denied"
	topic.ModerationVersion++
	post.ModerationVersion++
	topic.ModerationStatus, topic.ModerationReason, topic.ModeratedAt = "none", "", nil
	post.ModerationStatus, post.ModerationReason, post.ModeratedAt = "none", "", nil
	// Drafts are private and must never be published by moderation.
	if review {
		topic.Title, post.Content = title.Content, body.Content
		topic.ModerationStatus = "approved"
		if !title.Passed || !body.Passed {
			topic.ModerationStatus = "rejected"
			topic.Status = 0
		}
		now := time.Now()
		topic.ModeratedAt = &now
		topic.ModerationReason = boundedReason(strings.Trim(strings.Join([]string{title.Reason, body.Reason}, "; "), "; "))
		post.ModerationStatus, post.ModerationReason, post.ModeratedAt = topic.ModerationStatus, topic.ModerationReason, &now
	}
	// First-post visibility follows its topic, not an independent auto-review flag.
	// Clear only the legacy automatic rejection flag; retain manual topic blocks.
	if post.ProcessStatus == 1 && previouslyRejected {
		post.ProcessStatus = 0
	}
	analysis := markdown2html.AnalyzeTopicContentVersion(post.Content, 200, post.SourceVersion, true)
	topic.Excerpt = analysis.Description
	topic.FirstImageURL = analysis.FirstImageURL
	post.RenderedHTML = analysis.RenderedHTML
	post.RenderedVersion = markdown2html.GetPostVersion()
	oneboxservice.Retain(post)
	return analysis.PlainText, nil
}

// ReviewExcerpt never changes the topic's moderation status. An empty result keeps the existing excerpt.
func ReviewExcerpt(ctx context.Context, value string) (string, error) {
	config, err := sensitivewordservice.ReviewConfig()
	if err != nil {
		return "", err
	}
	if !config.Enabled {
		return value, nil
	}
	results, err := sensitivewordservice.CheckItems(ctx, config, sensitivewordservice.Item{Key: "body", Text: value})
	if err != nil {
		return "", err
	}
	result := results["body"]
	if !result.Passed {
		return "", nil
	}
	text := strings.Join(strings.Fields(result.Content), " ")
	if utf8.RuneCountInString(text) > 255 || strings.ContainsAny(text, "<>\x00") || strings.Contains(text, "```") {
		return "", nil
	}
	return text, nil
}

func ReviewPost(ctx context.Context, post *posts.Entity) error {
	config, err := sensitivewordservice.ReviewConfig()
	if err != nil {
		return err
	}
	review := config.Enabled
	var result sensitivewordservice.Result
	if review {
		results, err := sensitivewordservice.CheckItems(ctx, config, sensitivewordservice.Item{Key: "body", Text: post.Content})
		if err != nil {
			return err
		}
		result = results["body"]
	}
	if post.WasPublished() && post.PublishedAt == nil {
		publishedAt := post.CreatedAt
		post.PublishedAt = &publishedAt
	}
	previouslyRejected := post.ModerationStatus == "rejected" || post.ModerationStatus == "pending" || post.ModerationStatus == "denied"
	post.ModerationVersion++
	post.ModerationStatus, post.ModerationReason, post.ModeratedAt = "none", "", nil
	if previouslyRejected {
		post.ProcessStatus = 0
	}
	if review {
		post.Content = result.Content
		post.ModerationStatus = "approved"
		if !result.Passed {
			post.ModerationStatus, post.ProcessStatus = "rejected", 1
		}
		now := time.Now()
		post.ModeratedAt = &now
		post.ModerationReason = boundedReason(result.Reason)
	}
	if post.ProcessStatus == 0 && post.PublishedAt == nil {
		now := time.Now()
		post.PublishedAt = &now
	}
	post.RenderedHTML = markdown2html.PostMarkdownToHTMLVersion(post.Content, post.SourceVersion)
	post.RenderedVersion = markdown2html.GetPostVersion()
	oneboxservice.Retain(post)
	return nil
}

func boundedReason(reason string) string {
	runes := []rune(reason)
	if len(runes) > 512 {
		return string(runes[:509]) + "..."
	}
	return reason
}

// ValidateMode restricts the visibility policy while asynchronous review runs.
func ValidateMode(mode string) error {
	if mode != "after_review" && mode != "visible_then_review" {
		return fmt.Errorf("invalid moderation mode %q", mode)
	}
	return nil
}
