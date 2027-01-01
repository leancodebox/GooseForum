package forum

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/postservice"
	"github.com/leancodebox/GooseForum/app/service/topicunseenservice"
	"github.com/leancodebox/GooseForum/app/service/topicviewservice"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
	"github.com/spf13/cast"
)

const postWindowLimit = 20

func TopicDetail(c fiber.Ctx) {
	id := cast.ToUint64(c.Params("id"))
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
	requestedPostNo := cast.ToUint64(c.Params("postNo"))
	postNo := min(requestedPostNo, topic.PostSeq)

	window := loadTopicWindow(&topic, postNo)
	postservice.EnsureRenderedHTML(window.first)
	if loginUser.UserId > 0 && topic.UserId != loginUser.UserId && topic.IsPublished() && window.first.Id > 0 && c.Method() == http.MethodGet && !strings.Contains(c.Get("Purpose"), "prefetch") && !strings.Contains(c.Get("Sec-Purpose"), "prefetch") {
		account := component.AuthenticatedAccount(c, loginUser.UserId)
		if account.Id == 0 {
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
		component.InvalidateRequestTrust(c)
		c.Locals(accessSnapshotContextKey, nil)
		snapshot, ok = requestAccessSnapshot(c)
		if !ok {
			return
		}
	}
	props := buildTopicDetailProps(c, &topic, window)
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

type topicWindow struct {
	first               *posts.Entity
	items               []*posts.Entity
	anchorPostNo        uint64
	hasBefore, hasAfter bool
}

func loadTopicWindow(topic *topics.Entity, anchorPostNo uint64) topicWindow {
	w := topicWindow{anchorPostNo: anchorPostNo}
	if anchorPostNo <= 1 {
		w.items = posts.GetFirstPageByTopicId(topic.Id)
		w.hasAfter = topic.PostSeq > uint64(len(w.items))
	} else {
		w.items, w.hasBefore, w.hasAfter = anchoredTopicPosts(topic, anchorPostNo, postWindowLimit)
	}
	// The opening post usually belongs to the requested window.
	for _, post := range w.items {
		if post.Id == topic.FirstPostId {
			w.first = post
			return w
		}
	}
	var first posts.Entity
	if topic.FirstPostId != 0 {
		first = posts.Get(topic.FirstPostId)
	}
	if first.Id == 0 || first.TopicId != topic.Id {
		first, _ = posts.GetByTopicPostNoAtOrAfter(topic.Id, 1)
	}
	w.first = &first
	if anchorPostNo <= 1 && len(w.items) == 0 && first.Id != 0 {
		w.items = append(w.items, w.first)
	}
	return w
}

type PostWindowReq struct {
	TopicID      uint64 `form:"topicId" query:"topicId"`
	AnchorPostID uint64 `form:"anchorPostId" query:"anchorPostId"`
	AnchorPostNo uint64 `form:"anchorPostNo" query:"anchorPostNo"`
	BeforePostNo uint64 `form:"beforePostNo" query:"beforePostNo"`
	AfterPostNo  uint64 `form:"afterPostNo" query:"afterPostNo"`
	Limit        int    `form:"limit" query:"limit"`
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
	snapshot, err := component.RequestUser(req.Ctx, req.UserId).Resolve()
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
	case req.Params.AnchorPostNo > 0 || req.Params.AnchorPostID > 0:
		target := req.Params.AnchorPostNo
		if target > 0 && topicEntity.PostSeq > 0 {
			target = min(target, topicEntity.PostSeq)
		}
		if target == 0 {
			anchor := posts.Get(req.Params.AnchorPostID)
			if anchor.Id == 0 || anchor.TopicId != topicID || anchor.PostNo == 0 {
				return component.FailResponseCode(component.MessagePostNotFound, nil)
			}
			target = anchor.PostNo
		}
		postEntities, hasBefore, hasAfter = anchoredTopicPosts(&topicEntity, target, limit)
		if len(postEntities) == 0 {
			return component.FailResponseCode(component.MessagePostNotFound, nil)
		}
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
		&topicEntity,
		postEntities,
		loadPostRelations(postEntities, 0),
		req.UserId,
		canModeratePosts,
		hasBefore,
		hasAfter,
		int64(maxPostNo),
		maxPostNo,
		req.Params.AnchorPostID,
	))
}

// anchoredTopicPosts reads the expected window and one boundary row on each side.
func anchoredTopicPosts(topic *topics.Entity, target uint64, limit int) ([]*posts.Entity, bool, bool) {
	before := min(5, limit/2)
	start := target - min(target-1, uint64(before))
	readLimit := limit + 2
	if topic.PostSeq >= target {
		lastStart := topic.PostSeq - min(topic.PostSeq-1, uint64(limit-1))
		// Moving the start back must not move the lookahead before the target's
		// following replies if another writer has just appended to the topic.
		shift := start - min(start, lastStart)
		readLimit += int(shift)
		start -= shift
	}
	// The query uses an exclusive cursor. Include the row just before start.
	cursor := start - min(start, 2)
	items := posts.GetByTopicPostNoAfter(topic.Id, cursor, readLimit)
	anchor := 0
	for anchor < len(items) && items[anchor].PostNo < target {
		anchor++
	}
	// If the requested floor was deleted, prefer the next existing floor,
	// or the last remaining floor when the request is beyond the end.
	if len(items) > 0 && anchor == len(items) {
		anchor--
	}
	needed := max(before, limit-(len(items)-anchor))
	if cursor > 0 && anchor <= needed {
		// Gaps can leave too few earlier rows (including the boundary row).
		earlier := posts.GetByTopicPostNoBefore(topic.Id, cursor+1, needed-anchor+1)
		items = append(earlier, items...)
		anchor += len(earlier)
	}
	from := max(0, min(anchor-before, len(items)-limit))
	to := min(from+limit, len(items))
	return items[from:to], from > 0, to < len(items)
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

func renderNotFound(c fiber.Ctx) {
	renderNotFoundWithMessage(c, component.MessagePageNotFound)
}

func renderNotFoundWithMessage(c fiber.Ctx, messageCode component.MessageCode) {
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
