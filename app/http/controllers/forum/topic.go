package forum

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/transform"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/postservice"
	"github.com/leancodebox/GooseForum/app/service/topicunseenservice"
	"github.com/leancodebox/GooseForum/app/service/topicviewservice"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
	"github.com/spf13/cast"
)

const postWindowLimit = 20

func TopicDetail(c *gin.Context) {
	id := cast.ToUint64(c.Param("id"))
	if id == 0 {
		renderNotFound(c)
		return
	}

	topic := topics.Get(id)
	if topic.Id == 0 {
		renderNotFound(c)
		return
	}
	loginUser := component.GetLoginUser(c)
	if !canViewTopic(&topic, loginUser.UserId) {
		renderNotFound(c)
		return
	}
	snapshot, ok := requestAccessSnapshot(c)
	if !ok {
		return
	}
	if !snapshot.CanReadCategory(topic.MainCategoryId) {
		if loginUser.UserId == 0 {
			redirectGuestToLogin(c)
			return
		}
		renderNotFound(c)
		return
	}
	requestedPostNo := cast.ToUint64(c.Param("postNo"))
	postNo := min(requestedPostNo, topic.PostSeq)

	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 {
		firstPost, _ = posts.GetByTopicPostNoAtOrAfter(topic.Id, 1)
	}
	postservice.EnsureRenderedHTML(&firstPost)
	if loginUser.UserId > 0 && topic.UserId != loginUser.UserId && topic.IsPublished() && firstPost.Id > 0 && c.Request.Method == http.MethodGet && !strings.Contains(c.GetHeader("Purpose"), "prefetch") && !strings.Contains(c.GetHeader("Sec-Purpose"), "prefetch") {
		state, exists := c.Get("authenticatedAccount")
		account, valid := state.(users.AccountState)
		if !exists || !valid {
			account, _ = users.GetAccountState(loginUser.UserId)
		}
		if err := trustlevelservice.ReviewWithState(account, topic.Id, time.Now()); err != nil {
			slog.Warn("record trust visit failed", "userId", loginUser.UserId, "error", err)
		}
	}
	if loginUser.UserId > 0 {
		if err := topicunseenservice.MarkVisited(loginUser.UserId, topic.Id, topic.LastPostId, time.Now()); err != nil {
			slog.Warn("mark topic visited failed", "userId", loginUser.UserId, "topicId", topic.Id, "error", err)
		}
	}
	if current := component.GetUserShowByUserId(loginUser.UserId); current.TrustLevel != loginUser.TrustLevel {
		c.Set(accessSnapshotContextKey, nil)
		snapshot, ok = requestAccessSnapshot(c)
		if !ok {
			return
		}
	}
	props := buildTopicDetailProps(c, &topic, &firstPost, postNo)
	meta := buildTopicMeta(c, props.Topic, props.PostStream.Posts)
	guest := snapshot
	if loginUser.UserId != 0 {
		guest, _ = accesscontrol.Resolve(0)
	}
	if !topic.IsPublished() || !guest.CanReadCategory(topic.MainCategoryId) {
		meta.OpenGraph = nil
		meta.Twitter = nil
	} else if requestedPostNo > 1 {
		setReplyShareMeta(&meta, requestLang(c), props.Topic.Title, requestedPostNo, props.PostStream.Posts)
	}
	payload := PagePayload{
		Component: PageComponentTopic,
		Props:     props,
		Meta:      meta,
		Layout:    buildLayout(c, activeKeyForTopic(props.Topic)),
		URL:       buildPageURL(c),
		Version:   payloadVersion,
	}
	renderPage(c, "topic.gohtml", payload)
	if shouldCountTopicView(&topic) {
		topicviewservice.RecordView(topic.Id)
	}
}

type PostWindowReq struct {
	TopicID      uint64 `form:"topicId"`
	AnchorPostID uint64 `form:"anchorPostId"`
	AnchorPostNo uint64 `form:"anchorPostNo"`
	BeforePostNo uint64 `form:"beforePostNo"`
	AfterPostNo  uint64 `form:"afterPostNo"`
	Limit        int    `form:"limit"`
}

func PostWindow(req component.BetterRequest[PostWindowReq]) component.Response {
	topicID := req.Params.TopicID
	if topicID == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}

	topicEntity := topics.GetSimple(topicID)
	if topicEntity.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}
	if !canViewTopic(&topicEntity, req.UserId) {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}
	snapshot, err := accesscontrol.Resolve(req.UserId)
	if err != nil {
		slog.Error("resolve post window access snapshot failed", "userId", req.UserId, "topicId", topicID, "err", err)
		return component.FailResponse()
	}
	if !snapshot.CanReadCategory(topicEntity.MainCategoryId) {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}

	limit := req.Params.Limit
	if limit <= 0 || limit > 50 {
		limit = postWindowLimit
	}

	var postEntities []*posts.Entity
	hasBefore := false
	var hasAfter bool

	switch {
	case req.Params.AnchorPostNo > 0:
		anchor, ok := posts.GetByTopicPostNoAtOrAfter(topicID, req.Params.AnchorPostNo)
		if !ok {
			anchor, ok = posts.GetByTopicPostNoAtOrBefore(topicID, req.Params.AnchorPostNo)
		}
		if !ok || anchor.Id == 0 || anchor.TopicId != topicID || anchor.PostNo < 1 {
			return component.FailResponseCode(component.MessagePostNotFound, nil)
		}
		postEntities, hasBefore, hasAfter = buildAnchoredPostWindow(
			&anchor,
			limit,
			func(queryLimit int) []*posts.Entity {
				return posts.GetByTopicPostNoBefore(topicID, anchor.PostNo, queryLimit)
			},
			func(queryLimit int) []*posts.Entity {
				return posts.GetByTopicPostNoAfter(topicID, anchor.PostNo, queryLimit)
			},
		)
	case req.Params.AnchorPostID > 0:
		anchor := posts.Get(req.Params.AnchorPostID)
		if anchor.Id == 0 || anchor.TopicId != topicID || anchor.PostNo < 1 {
			return component.FailResponseCode(component.MessagePostNotFound, nil)
		}
		postEntities, hasBefore, hasAfter = buildAnchoredPostWindow(
			&anchor,
			limit,
			func(queryLimit int) []*posts.Entity {
				return posts.GetByTopicIdBefore(topicID, anchor.Id, queryLimit)
			},
			func(queryLimit int) []*posts.Entity {
				return posts.GetByTopicIdAfter(topicID, anchor.Id, queryLimit)
			},
		)
	case req.Params.BeforePostNo > 0:
		postEntities = posts.GetByTopicPostNoBefore(topicID, req.Params.BeforePostNo, limit+1)
		hasBefore = len(postEntities) > limit
		if hasBefore {
			postEntities = postEntities[1:]
		}
		hasAfter = true
	case req.Params.AfterPostNo > 0:
		postEntities = posts.GetByTopicPostNoAfter(topicID, req.Params.AfterPostNo, limit+1)
		hasAfter = len(postEntities) > limit
		if hasAfter {
			postEntities = postEntities[:limit]
		}
		hasBefore = true
	default:
		postEntities = posts.GetByTopicPostNoAfter(topicID, 0, limit+1)
		hasAfter = len(postEntities) > limit
		if hasAfter {
			postEntities = postEntities[:limit]
		}
	}

	userIDs := make([]uint64, 0, len(postEntities))
	seenUserIDs := make(map[uint64]struct{}, len(postEntities))
	for _, item := range postEntities {
		if item == nil {
			continue
		}
		if _, seen := seenUserIDs[item.UserId]; seen {
			continue
		}
		seenUserIDs[item.UserId] = struct{}{}
		userIDs = append(userIDs, item.UserId)
	}
	userMap := users.GetMapByIds(userIDs)
	selectedBadges := transform.SelectedWornBadgeCodes(userMap)
	wornBadges := badgeservice.GetWornBadges(selectedBadges)
	canModeratePosts := accesscontrol.CanUserManageAnyCategory(req.UserId, topicEntity.CategoryIds)
	maxPostNo := uint64(0)
	if topicEntity.PostSeq > 0 {
		maxPostNo = topicEntity.PostSeq
	}
	if maxPostNo == 0 && topicEntity.ReplyCount > 0 {
		maxPostSeq := posts.GetMaxPostNoByTopicId(topicID)
		if maxPostSeq > 0 {
			maxPostNo = maxPostSeq
		}
	}

	return component.SuccessResponse(buildPostWindowPayloadFromEntities(
		postEntities,
		userMap,
		selectedBadges,
		wornBadges,
		req.UserId,
		canModeratePosts,
		hasBefore,
		hasAfter,
		int64(maxPostNo),
		maxPostNo,
		req.Params.AnchorPostID,
	))
}

func buildAnchoredPostWindow(
	anchor *posts.Entity,
	limit int,
	loadBefore func(int) []*posts.Entity,
	loadAfter func(int) []*posts.Entity,
) ([]*posts.Entity, bool, bool) {
	beforeLimit := min(5, limit/2)
	afterLimit := limit - beforeLimit - 1
	beforePosts := loadBefore(beforeLimit + 1)
	afterPosts := loadAfter(afterLimit + 1)
	hasBefore := len(beforePosts) > beforeLimit
	hasAfter := len(afterPosts) > afterLimit
	if hasBefore {
		beforePosts = beforePosts[1:]
	}
	if hasAfter {
		afterPosts = afterPosts[:afterLimit]
	}
	window := make([]*posts.Entity, 0, len(beforePosts)+1+len(afterPosts))
	window = append(window, beforePosts...)
	window = append(window, anchor)
	window = append(window, afterPosts...)
	return window, hasBefore, hasAfter
}

func canViewTopic(entity *topics.Entity, userID uint64) bool {
	if entity.Status != 1 {
		return userID != 0 && userID == entity.UserId
	}
	if entity.ProcessStatus != 0 && !accesscontrol.CanUserManageAnyCategory(userID, entity.CategoryIds) {
		return false
	}
	return true
}

func shouldCountTopicView(entity *topics.Entity) bool {
	return entity.IsPublished()
}

func renderNotFound(c *gin.Context) {
	renderNotFoundWithMessage(c, component.MessagePageNotFound)
}

func renderNotFoundWithMessage(c *gin.Context, messageCode component.MessageCode) {
	payload := PagePayload{
		Component: PageComponentError,
		Props: ErrorPageProps{
			Code:        "404",
			Title:       i18n.T(requestLang(c), "meta.notFound"),
			MessageCode: messageCode,
		},
		Meta: PageMeta{
			Title: pageTitle(i18n.T(requestLang(c), "meta.notFound")),
		},
		Layout:  buildLayout(c, "topics"),
		URL:     buildPageURL(c),
		Version: payloadVersion,
	}

	renderPageWithStatus(c, http.StatusNotFound, "error.gohtml", payload)
}

func activeKeyForTopic(topic TopicDetailPayload) string {
	if len(topic.Categories) > 0 {
		return "category_" + cast.ToString(topic.Categories[0].ID)
	}
	return "topics"
}
