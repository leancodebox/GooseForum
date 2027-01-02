package forum

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/pageutil"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/transform"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/reports"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/searchservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
	"gorm.io/gorm"
)

const moderationPageSize = 20

func Moderation(c *gin.Context) {
	userID := component.LoginUserId(c)
	global, categoryIDs, ok := moderationAccessScope(userID)
	if !ok {
		renderNotFound(c)
		return
	}
	pageNum := moderationPage(c)
	availableCategories := moderationCategories(global, categoryIDs)
	if len(availableCategories) == 0 {
		renderNotFound(c)
		return
	}
	categoryID := moderationCategoryID(c, availableCategories)

	pageData := topics.PageForModeration(topics.ModerationPageQuery{
		Page:                pageNum,
		PageSize:            moderationPageSize,
		FilterProcessStatus: true,
		ProcessStatus:       1,
		CategoryIDs:         []uint64{categoryID},
	})
	renderPage(c, Page{
		Component: page.Moderation,
		Props: page.ModerationPageProps{
			CategoryTabs: buildModerationCategoryTabs(availableCategories, categoryID),
			Topics:       buildTopicPayloads(transform.Topics2Vo(moderationEntityPointers(pageData.Data), hotdataserve.CategoryMap())),
			Pagination: buildPagePagination(pageData.Page, pageData.HasNext, func(nextPage int) string {
				return buildModerationPageURL(categoryID, nextPage)
			}),
		},
		Meta: page.Meta{
			Title:       pageTitle(i18n.T(requestLang(c), "meta.moderation")),
			Description: i18n.T(requestLang(c), "meta.moderationDesc"),
		},
		ActiveKey: "moderation",
	})
}

func moderationPage(c *gin.Context) int {
	pageNum, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || pageNum < 1 {
		return 1
	}
	return pageNum
}

type ModerationTopicStatusReq struct {
	TopicId uint64 `json:"topicId" validate:"required"`
	Action  string `json:"action" validate:"oneof=ban unban"`
}

type ModerationLogListReq struct {
	Cursor   uint64 `json:"cursor"`
	PageSize int    `json:"pageSize"`
}

type ModerationLogListResponse struct {
	Items      []ModerationLogItem `json:"items"`
	NextCursor uint64              `json:"nextCursor"`
	HasNext    bool                `json:"hasNext"`
}

type CreateReportReq struct {
	TargetType string `json:"targetType" validate:"required,oneof=topic post"`
	TargetId   uint64 `json:"targetId" validate:"required"`
	Reason     string `json:"reason" validate:"required,oneof=spam abuse illegal irrelevant other"`
	Note       string `json:"note"`
}

type ModerationReportListReq struct {
	Status   string `json:"status" validate:"omitempty,oneof=open closed resolved rejected"`
	Cursor   uint64 `json:"cursor"`
	PageSize int    `json:"pageSize"`
	Category uint64 `json:"category"`
}

type ModerationReportStatusReq struct {
	Id     uint64 `json:"id" validate:"required"`
	Action string `json:"action" validate:"oneof=ban resolve reject"`
}

type ModerationPostStatusReq struct {
	PostId uint64 `json:"postId" validate:"required"`
	Action string `json:"action" validate:"oneof=ban unban"`
}

type ModerationReportListResponse struct {
	Items      []ModerationReportItem `json:"items"`
	NextCursor uint64                 `json:"nextCursor"`
	HasNext    bool                   `json:"hasNext"`
}

type ModerationReportItem struct {
	ID         uint64                      `json:"id"`
	TargetType string                      `json:"targetType"`
	TargetID   uint64                      `json:"targetId"`
	TargetURL  string                      `json:"targetUrl"`
	Title      string                      `json:"title"`
	Excerpt    string                      `json:"excerpt"`
	Reason     string                      `json:"reason"`
	Note       string                      `json:"note"`
	Status     string                      `json:"status"`
	Resolution string                      `json:"resolution"`
	Reporter   page.TopicAuthorPayload     `json:"reporter"`
	Handler    page.TopicAuthorPayload     `json:"handler"`
	Categories []page.TopicCategoryPayload `json:"categories"`
	CreatedAt  string                      `json:"createdAt"`
	HandledAt  string                      `json:"handledAt,omitempty"`
}

type ModerationLogItem struct {
	ID          uint64                      `json:"id"`
	Action      string                      `json:"action"`
	Actor       page.TopicAuthorPayload     `json:"actor"`
	Subject     ModerationLogSubject        `json:"subject"`
	Categories  []page.TopicCategoryPayload `json:"categories"`
	MessageCode string                      `json:"messageCode"`
	Params      map[string]any              `json:"params"`
	CreatedAt   string                      `json:"createdAt"`
}

type ModerationLogSubject struct {
	Type    string `json:"type"`
	ID      uint64 `json:"id"`
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`
	Excerpt string `json:"excerpt,omitempty"`
}

func UpdateModerationTopicStatus(req component.BetterRequest[ModerationTopicStatusReq]) component.Response {
	topic := topics.Get(req.Params.TopicId)
	if topic.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}
	if !accesscontrol.CanUserManageAnyCategory(req.UserId, topic.CategoryIds) {
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}
	nextStatus := moderationTargetStatus(req.Params.Action)
	if topic.ProcessStatus == nextStatus {
		return component.SuccessResponse(true)
	}
	if err := topicservice.UpdateTopicProcessStatus(&topic, nextStatus); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	hotdataserve.ClearTopicCategoryCache()
	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 {
		firstPost, _ = posts.GetByTopicPostNoAtOrAfter(topic.Id, 1)
	}
	if _, err := searchservice.BuildSingleTopicSearchDocument(&topic, &firstPost); err != nil {
		slog.Error("failed to rebuild topic search document", "topicId", topic.Id, "err", err)
	}
	moderationservice.TopicStatusChanged(req.UserId, topic.Id, topic.Title, nextStatus == 1)
	return component.SuccessResponse(true)
}

func CreateReport(req component.BetterRequest[CreateReportReq]) component.Response {
	target, ok := reportTargetInfo(req.Params.TargetType, req.Params.TargetId, req.UserId)
	if !ok {
		return component.FailResponseCode(component.MessageReportTargetInvalid, nil)
	}
	topic := topics.GetSimple(target.TopicID)
	snapshot, err := accesscontrol.Resolve(req.UserId)
	if err != nil || topic.Id == 0 || !topic.IsPublished() || !snapshot.CanReadCategory(topic.MainCategoryId) {
		return component.FailResponseCode(component.MessageReportTargetInvalid, nil)
	}
	if target.UserID == req.UserId {
		return component.FailResponseCode(component.MessageReportOwnContent, nil)
	}
	report, created, err := reports.CreateOpen(reports.Entity{
		TargetType: req.Params.TargetType,
		TargetId:   req.Params.TargetId,
		TopicId:    target.TopicID,
		ReporterId: req.UserId,
		Reason:     req.Params.Reason,
		Note:       trimReportNote(req.Params.Note),
	})
	if err != nil {
		return component.FailResponseCode(component.MessageReportCreateFailed, nil)
	}
	if !created {
		return component.FailResponseCode(component.MessageReportDuplicate, nil)
	}
	moderationservice.InvalidateTopic(target.TopicID)
	eventbus.Publish(context.Background(), &eventhandlers.ReportCreatedEvent{
		ReportId:   report.Id,
		TargetType: report.TargetType,
		TargetId:   report.TargetId,
		TopicId:    report.TopicId,
		ReporterId: report.ReporterId,
		Reason:     report.Reason,
	})
	return component.SuccessResponse(true)
}

func UpdateModerationPostStatus(req component.BetterRequest[ModerationPostStatusReq]) component.Response {
	post := posts.Get(req.Params.PostId)
	if post.Id == 0 {
		return component.FailResponseCode(component.MessagePostNotFound, nil)
	}
	topic := topics.GetSimple(post.TopicId)
	if topic.Id == 0 || !accesscontrol.CanUserManageAnyCategory(req.UserId, topic.CategoryIds) {
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}
	nextStatus := moderationTargetStatus(req.Params.Action)
	if post.ProcessStatus == nextStatus && post.ModerationStatus != "pending" {
		return component.SuccessResponse(true)
	}
	if err := posts.UpdateProcessStatus(post.Id, nextStatus); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	hotdataserve.ClearTopicListCache()
	eventbus.Publish(context.Background(), &eventhandlers.PostUpdatedEvent{TopicID: topic.Id})
	userMap := users.GetMapByIds([]uint64{post.UserId})
	author := userPayload(post.UserId, userMap)
	moderationservice.PostStatusChanged(req.UserId, moderationservice.PostSnapshot{
		PostId:       post.Id,
		TopicId:      post.TopicId,
		TopicTitle:   topic.Title,
		PostNo:       post.PostNo,
		PostAuthorId: post.UserId,
		PostAuthor:   author.Username,
		Excerpt:      moderationExcerpt(post.Content),
	}, nextStatus == 1)
	return component.SuccessResponse(true)
}

func ModerationReportList(req component.BetterRequest[ModerationReportListReq]) component.Response {
	if _, _, ok := moderationAccessScope(req.UserId); !ok {
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}
	pageSize := pageutil.BoundPageSizeWithRange(req.Params.PageSize, 10, 50)
	status := req.Params.Status
	if status == "" {
		status = reports.StatusOpen
	}
	items, nextCursor, hasNext, err := moderationReportPage(req.UserId, status, req.Params.Category, req.Params.Cursor, pageSize)
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(ModerationReportListResponse{
		Items:      items,
		NextCursor: nextCursor,
		HasNext:    hasNext,
	})
}

func UpdateModerationReportStatus(req component.BetterRequest[ModerationReportStatusReq]) component.Response {
	report := reports.Get(req.Params.Id)
	if report.Id == 0 {
		return component.FailResponseCode(component.MessageReportNotFound, nil)
	}
	if !canModerateReportTarget(req.UserId, report.TargetType, report.TargetId) {
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}
	nextStatus := reports.StatusResolved
	resolution := reports.ResolutionBanned
	switch req.Params.Action {
	case "reject":
		nextStatus = reports.StatusRejected
		resolution = reports.ResolutionIgnored
	case "resolve":
		resolution = ""
	}
	if err := reports.UpdateStatus(report.Id, nextStatus, resolution, req.UserId); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	moderationservice.ReportStatusChanged(req.UserId, buildReportLogSnapshot(report, resolution), nextStatus)
	moderationservice.InvalidateTopic(reportTopicID(report))
	return component.SuccessResponse(true)
}

func ModerationLogList(req component.BetterRequest[ModerationLogListReq]) component.Response {
	global, categoryIDs, ok := moderationAccessScope(req.UserId)
	if !ok {
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}
	pageSize := pageutil.BoundPageSizeWithRange(req.Params.PageSize, 10, 50)
	items, nextCursor, hasNext, err := moderationLogPage(global, categoryIDs, req.Params.Cursor, pageSize)
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(ModerationLogListResponse{
		Items:      items,
		NextCursor: nextCursor,
		HasNext:    hasNext,
	})
}

func moderationTargetStatus(actionType string) int8 {
	if actionType == "unban" {
		return 0
	}
	return 1
}

type reportTargetInfoData struct {
	UserID    uint64
	ArticleID uint64
	TopicID   uint64
}

func reportTargetInfo(targetType string, targetID uint64, userID uint64) (reportTargetInfoData, bool) {
	switch targetType {
	case reports.TargetTopic:
		topic := topics.GetSimple(targetID)
		if topic.Id == 0 || !canViewTopic(&topic, userID) {
			return reportTargetInfoData{}, false
		}
		return reportTargetInfoData{UserID: topic.UserId, ArticleID: topic.Id, TopicID: topic.Id}, true
	case reports.TargetPost:
		post := posts.Get(targetID)
		if post.Id == 0 || post.ProcessStatus != 0 {
			return reportTargetInfoData{}, false
		}
		topic := topics.GetSimple(post.TopicId)
		if topic.Id == 0 || !canViewTopic(&topic, userID) {
			return reportTargetInfoData{}, false
		}
		return reportTargetInfoData{UserID: post.UserId, ArticleID: topic.Id, TopicID: topic.Id}, true
	default:
		return reportTargetInfoData{}, false
	}
}

func reportTopicID(record reports.Entity) uint64 {
	if record.TopicId > 0 {
		return record.TopicId
	}
	if record.TargetType == reports.TargetTopic {
		return record.TargetId
	}
	if record.TargetType == reports.TargetPost {
		return posts.Get(record.TargetId).TopicId
	}
	return 0
}

func trimReportNote(note string) string {
	runes := []rune(strings.TrimSpace(note))
	if len(runes) > 300 {
		runes = runes[:300]
	}
	return string(runes)
}

func moderationExcerpt(content string) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) > 120 {
		runes = runes[:120]
	}
	return string(runes)
}

func buildReportLogSnapshot(record reports.Entity, resolution string) moderationservice.ReportSnapshot {
	userMap := users.GetMapByIds([]uint64{record.ReporterId})
	reporter := userPayload(record.ReporterId, userMap)
	snapshot := moderationservice.ReportSnapshot{
		ReportId:   record.Id,
		TargetType: record.TargetType,
		TargetId:   record.TargetId,
		Reason:     record.Reason,
		Resolution: resolution,
		ReporterId: record.ReporterId,
		Reporter:   reporter.Username,
	}
	switch record.TargetType {
	case reports.TargetTopic:
		topic := topics.Get(record.TargetId)
		if topic.Id > 0 {
			snapshot.TopicId = topic.Id
			snapshot.TopicTitle = topic.Title
			snapshot.TargetURL = urlconfig.PostDetail(topic.Id)
			snapshot.Excerpt = moderationExcerpt(topic.Excerpt)
		}
	case reports.TargetPost:
		post := posts.Get(record.TargetId)
		if post.Id > 0 {
			topic := topics.Get(post.TopicId)
			snapshot.TopicId = post.TopicId
			snapshot.TopicTitle = topic.Title
			snapshot.PostNo = post.PostNo
			snapshot.TargetURL = urlconfig.PostDetailAt(post.TopicId, post.PostNo)
			snapshot.Excerpt = moderationExcerpt(post.Content)
		}
	}
	return snapshot
}

func canModerateReportTarget(userID uint64, targetType string, targetID uint64) bool {
	categoryIDs, ok := reportTargetCategories(targetType, targetID)
	return ok && accesscontrol.CanUserManageAnyCategory(userID, categoryIDs)
}

func reportTargetCategories(targetType string, targetID uint64) ([]uint64, bool) {
	switch targetType {
	case reports.TargetTopic:
		topic := topics.Get(targetID)
		return topic.CategoryIds, topic.Id > 0
	case reports.TargetPost:
		post := posts.Get(targetID)
		if post.Id == 0 {
			return nil, false
		}
		topic := topics.Get(post.TopicId)
		return topic.CategoryIds, topic.Id > 0
	default:
		return nil, false
	}
}

func moderationCategoryID(c *gin.Context, categories []page.TopicCategoryPayload) uint64 {
	requested, err := strconv.ParseUint(c.Query("category"), 10, 64)
	if err == nil && requested > 0 {
		for _, category := range categories {
			if category.ID == requested {
				return requested
			}
		}
	}
	return categories[0].ID
}

func moderationAccessScope(userID uint64) (global bool, categoryIDs []uint64, ok bool) {
	global, categoryIDs, err := accesscontrol.ManagementScope(userID)
	if err != nil || !global && len(categoryIDs) == 0 {
		return false, nil, false
	}
	return global, categoryIDs, true
}

func buildModerationCategoryTabs(categories []page.TopicCategoryPayload, activeID uint64) []page.TabPayload {
	tabs := make([]page.TabPayload, 0, len(categories))
	for _, category := range categories {
		tabs = append(tabs, page.TabPayload{
			Key:    strconv.FormatUint(category.ID, 10),
			Label:  category.Name,
			Color:  category.Color,
			URL:    buildModerationPageURL(category.ID, 1),
			Active: category.ID == activeID,
		})
	}
	return tabs
}

func buildModerationPageURL(categoryID uint64, pageNum int) string {
	values := url.Values{}
	if categoryID > 0 {
		values.Set("category", strconv.FormatUint(categoryID, 10))
	}
	if pageNum > 1 {
		values.Set("page", strconv.Itoa(pageNum))
	}
	if encoded := values.Encode(); encoded != "" {
		return "/moderation?" + encoded
	}
	return "/moderation"
}

func moderationCategories(global bool, categoryIDs []uint64) []page.TopicCategoryPayload {
	categories := hotdataserve.GetCategory()
	allowed := map[uint64]bool{}
	if global {
		for _, category := range categories {
			if category != nil {
				allowed[category.Id] = true
			}
		}
	} else {
		for _, categoryID := range categoryIDs {
			allowed[categoryID] = true
		}
	}
	res := make([]page.TopicCategoryPayload, 0, len(allowed))
	for _, category := range categories {
		if category == nil || !allowed[category.Id] {
			continue
		}
		res = append(res, page.TopicCategoryPayload{
			ID:    category.Id,
			Name:  category.Name,
			URL:   categoryURL(category),
			Color: category.Color,
		})
	}
	return res
}

func moderationEntityPointers(data []topics.Entity) []*topics.Entity {
	res := make([]*topics.Entity, 0, len(data))
	for i := range data {
		res = append(res, &data[i])
	}
	return res
}

func buildModerationLogItems(records []moderationLog.Entity, topicMap map[uint64]*topics.Entity) []ModerationLogItem {
	if len(records) == 0 {
		return []ModerationLogItem{}
	}
	actorIDs := make([]uint64, 0, len(records))
	for _, record := range records {
		actorIDs = appendUniqueUint64(actorIDs, record.ActorUserId)
	}
	userMap := users.GetMapByIds(actorIDs)
	items := make([]ModerationLogItem, 0, len(records))
	for _, record := range records {
		payload := record.Payload
		if payload.Params == nil {
			payload.Params = map[string]any{}
		}
		subject := moderationLogSubject(record, payload.Params, topicMap)
		items = append(items, ModerationLogItem{
			ID:          record.Id,
			Action:      record.Action,
			Actor:       userPayload(record.ActorUserId, userMap),
			Subject:     subject,
			Categories:  moderationLogCategories(record, payload.Params, topicMap),
			MessageCode: payload.MessageCode,
			Params:      payload.Params,
			CreatedAt:   record.CreatedAt.Format(time.DateTime),
		})
	}
	return items
}

func moderationLogPage(global bool, categoryIDs []uint64, cursor uint64, pageSize int) ([]ModerationLogItem, uint64, bool, error) {
	const scanBatchSize = 100
	wanted := pageSize + 1
	items := make([]ModerationLogItem, 0, wanted)
	allowed := make(map[uint64]struct{}, len(categoryIDs))
	for _, categoryID := range categoryIDs {
		allowed[categoryID] = struct{}{}
	}
	for len(items) < wanted {
		pageRecords, err := moderationLog.CursorPage(moderationLog.CursorPageQuery{Cursor: cursor, PageSize: scanBatchSize})
		if err != nil {
			return nil, 0, false, err
		}
		if len(pageRecords) == 0 {
			break
		}
		topicMap := moderationLogTopicMap(pageRecords)
		records := pageRecords
		if !global {
			records = moderationLogRecordsInScope(records, allowed, topicMap)
		}
		for _, item := range buildModerationLogItems(records, topicMap) {
			items = append(items, item)
			if len(items) == wanted {
				break
			}
		}
		cursor = pageRecords[len(pageRecords)-1].Id
		if len(pageRecords) < scanBatchSize {
			break
		}
	}
	items, nextCursor, hasNext := pageutil.TrimCursorPage(items, pageSize, func(item ModerationLogItem) uint64 {
		return item.ID
	})
	return items, nextCursor, hasNext, nil
}

func moderationLogTopicMap(records []moderationLog.Entity) map[uint64]*topics.Entity {
	topicIDs := make([]uint64, 0, len(records))
	for _, record := range records {
		if record.SubjectType == moderationLog.SubjectTopic {
			topicIDs = appendUniqueUint64(topicIDs, record.SubjectId)
		}
		if record.Payload.Params != nil {
			topicIDs = appendUniqueUint64(topicIDs, uint64FromParam(record.Payload.Params["topicId"]))
		}
	}
	return topics.GetPointerMapByIds(topicIDs)
}

func moderationLogRecordsInScope(records []moderationLog.Entity, allowed map[uint64]struct{}, topicMap map[uint64]*topics.Entity) []moderationLog.Entity {
	result := make([]moderationLog.Entity, 0, len(records))
	for _, record := range records {
		for _, categoryID := range moderationLogCategoryIDs(record, record.Payload.Params, topicMap) {
			if _, ok := allowed[categoryID]; !ok {
				continue
			}
			result = append(result, record)
			break
		}
	}
	return result
}

func moderationLogCategoryIDs(record moderationLog.Entity, params map[string]any, topicMap map[uint64]*topics.Entity) []uint64 {
	if record.SubjectType == moderationLog.SubjectCategory {
		return []uint64{record.SubjectId}
	}
	topicID := record.SubjectId
	if record.SubjectType != moderationLog.SubjectTopic {
		topicID = uint64FromParam(params["topicId"])
	}
	if topic := topicMap[topicID]; topic != nil {
		return topic.CategoryIds
	}
	return nil
}

func moderationLogCategories(record moderationLog.Entity, params map[string]any, topicMap map[uint64]*topics.Entity) []page.TopicCategoryPayload {
	categoryIDs := moderationLogCategoryIDs(record, params, topicMap)
	if len(categoryIDs) > 0 {
		return categoryPayloads(categoryIDs, hotdataserve.CategoryMap())
	}
	return []page.TopicCategoryPayload{}
}

func moderationLogSubject(record moderationLog.Entity, params map[string]any, topicMap map[uint64]*topics.Entity) ModerationLogSubject {
	switch record.SubjectType {
	case moderationLog.SubjectTopic:
		subject := ModerationLogSubject{Type: record.SubjectType, ID: record.SubjectId, Title: fmt.Sprint(params["title"])}
		if topic := topicMap[record.SubjectId]; topic != nil {
			subject.Title = topic.Title
			subject.URL = urlconfig.PostDetail(topic.Id)
			subject.Excerpt = topic.Excerpt
		} else if subject.ID > 0 {
			subject.URL = urlconfig.PostDetail(subject.ID)
		}
		if subject.Title == "" || subject.Title == "<nil>" {
			subject.Title = fmt.Sprintf("#%d", subject.ID)
		}
		return subject
	case moderationLog.SubjectCategory:
		title := fmt.Sprint(params["categoryName"])
		if title == "" || title == "<nil>" {
			title = fmt.Sprintf("#%d", record.SubjectId)
		}
		return ModerationLogSubject{Type: record.SubjectType, ID: record.SubjectId, Title: title}
	case moderationLog.SubjectPost:
		title := fmt.Sprint(params["title"])
		topicID := uint64FromParam(params["topicId"])
		postNo := uint64FromParam(params["postNo"])
		excerpt := fmt.Sprint(params["excerpt"])
		if (title == "" || title == "<nil>") && topicID > 0 {
			if topic := topicMap[topicID]; topic != nil {
				title = topic.Title
			}
		}
		if title == "" || title == "<nil>" {
			title = fmt.Sprintf("#%d", record.SubjectId)
		}
		subject := ModerationLogSubject{Type: record.SubjectType, ID: record.SubjectId, Title: postLogTitle(title, postNo), Excerpt: excerpt}
		if topicID > 0 {
			subject.URL = urlconfig.PostDetailAt(topicID, postNo)
		}
		return subject
	case moderationLog.SubjectReport:
		title := fmt.Sprint(params["title"])
		if title == "" || title == "<nil>" {
			title = fmt.Sprintf("举报 #%d", record.SubjectId)
		}
		postNo := uint64FromParam(params["postNo"])
		if postNo > 0 {
			title = postLogTitle(title, postNo)
		}
		subject := ModerationLogSubject{Type: record.SubjectType, ID: record.SubjectId, Title: title, Excerpt: fmt.Sprint(params["excerpt"])}
		if targetURL := fmt.Sprint(params["targetUrl"]); targetURL != "" && targetURL != "<nil>" {
			subject.URL = targetURL
		}
		return subject
	case moderationLog.SubjectUser:
		title := fmt.Sprint(params["username"])
		if title == "" || title == "<nil>" {
			title = fmt.Sprintf("#%d", record.SubjectId)
		}
		return ModerationLogSubject{Type: record.SubjectType, ID: record.SubjectId, Title: title}
	default:
		return ModerationLogSubject{Type: moderationLog.SubjectSystem, ID: record.SubjectId, Title: fmt.Sprintf("#%d", record.SubjectId)}
	}
}

func postLogTitle(topicTitle string, postNo uint64) string {
	if postNo == 0 {
		return topicTitle
	}
	return fmt.Sprintf("%s #%d", topicTitle, postNo)
}

func uint64FromParam(value any) uint64 {
	switch v := value.(type) {
	case uint64:
		return v
	case uint:
		return uint64(v)
	case int:
		return uint64(v)
	case int64:
		return uint64(v)
	case float64:
		return uint64(v)
	default:
		return 0
	}
}

func moderationReportPage(userID uint64, status string, categoryID uint64, cursor uint64, pageSize int) ([]ModerationReportItem, uint64, bool, error) {
	scopeCategoryIDs, ok := reportScopeCategoryIDs(userID, categoryID)
	if !ok {
		return []ModerationReportItem{}, 0, false, nil
	}
	query := reports.CursorPageQuery{
		Cursor:           cursor,
		PageSize:         uint64(pageSize + 1),
		ScopeCategoryIDs: scopeCategoryIDs,
	}
	if status == "closed" {
		query.Statuses = []string{reports.StatusResolved, reports.StatusRejected}
	} else {
		query.Status = status
	}
	records, err := reports.CursorPage(query)
	if err != nil {
		return nil, 0, false, err
	}
	pageRecords, nextCursor, hasNext := pageutil.TrimCursorPage(records, pageSize, func(record reports.Entity) uint64 {
		return record.Id
	})
	batchMaps := reportBatchMaps(pageRecords)
	items := make([]ModerationReportItem, 0, len(pageRecords))
	for _, record := range pageRecords {
		item, ok := buildModerationReportItem(userID, categoryID, record, batchMaps)
		if ok {
			items = append(items, item)
		}
	}
	return items, nextCursor, hasNext, nil
}

func reportScopeCategoryIDs(userID uint64, categoryID uint64) ([]uint64, bool) {
	global, categoryIDs, ok := moderationAccessScope(userID)
	if !ok {
		return nil, false
	}
	if global {
		if categoryID > 0 {
			return []uint64{categoryID}, true
		}
		return nil, true
	}
	if categoryID == 0 {
		return categoryIDs, len(categoryIDs) > 0
	}
	if slices.Contains(categoryIDs, categoryID) {
		return []uint64{categoryID}, true
	}
	return nil, false
}

type moderationReportBatchMaps struct {
	TopicMap map[uint64]topics.Entity
	PostMap  map[uint64]*posts.Entity
	UserMap  map[uint64]*users.EntityComplete
}

func reportBatchMaps(records []reports.Entity) moderationReportBatchMaps {
	topicIDs := make([]uint64, 0, len(records))
	postIDs := make([]uint64, 0, len(records))
	userIDs := make([]uint64, 0, len(records)*2)
	for _, record := range records {
		userIDs = appendUniqueUint64(userIDs, record.ReporterId)
		userIDs = appendUniqueUint64(userIDs, record.HandlerId)
		topicIDs = appendUniqueUint64(topicIDs, record.TopicId)
		if record.TargetType == reports.TargetTopic {
			topicIDs = appendUniqueUint64(topicIDs, record.TargetId)
		}
		if record.TargetType == reports.TargetPost {
			postIDs = appendUniqueUint64(postIDs, record.TargetId)
		}
	}
	postMap := postMapByIDs(postIDs)
	for _, post := range postMap {
		topicIDs = appendUniqueUint64(topicIDs, post.TopicId)
	}
	return moderationReportBatchMaps{
		TopicMap: topics.GetMapByIds(topicIDs),
		PostMap:  postMap,
		UserMap:  users.GetMapByIds(userIDs),
	}
}

func postMapByIDs(ids []uint64) map[uint64]*posts.Entity {
	return posts.GetMapByIds(ids)
}

func reportCategoriesFromMaps(record reports.Entity, batchMaps moderationReportBatchMaps) ([]uint64, bool) {
	switch record.TargetType {
	case reports.TargetTopic:
		topic := batchMaps.TopicMap[record.TargetId]
		if topic.Id == 0 {
			return nil, false
		}
		return topic.CategoryIds, true
	case reports.TargetPost:
		topicID := record.TopicId
		if topicID == 0 {
			post := batchMaps.PostMap[record.TargetId]
			if post == nil {
				return nil, false
			}
			topicID = post.TopicId
		}
		topic := batchMaps.TopicMap[topicID]
		if topic.Id == 0 {
			return nil, false
		}
		return topic.CategoryIds, true
	default:
		return nil, false
	}
}

func buildModerationReportItem(userID uint64, categoryID uint64, record reports.Entity, batchMaps moderationReportBatchMaps) (ModerationReportItem, bool) {
	categoryIDs, ok := reportCategoriesFromMaps(record, batchMaps)
	if !ok || !accesscontrol.CanUserManageAnyCategory(userID, categoryIDs) {
		return ModerationReportItem{}, false
	}
	if categoryID > 0 && !slices.Contains(categoryIDs, categoryID) {
		return ModerationReportItem{}, false
	}
	resolution := record.Resolution
	if resolution == "" && record.Status == reports.StatusRejected {
		resolution = reports.ResolutionIgnored
	}
	item := ModerationReportItem{
		ID:         record.Id,
		TargetType: record.TargetType,
		TargetID:   record.TargetId,
		Reason:     record.Reason,
		Note:       record.Note,
		Status:     record.Status,
		Resolution: resolution,
		Reporter:   userPayload(record.ReporterId, batchMaps.UserMap),
		Handler:    userPayload(record.HandlerId, batchMaps.UserMap),
		Categories: categoryPayloads(categoryIDs, hotdataserve.CategoryMap()),
		CreatedAt:  record.CreatedAt.Format(time.DateTime),
	}
	if record.HandledAt != nil {
		item.HandledAt = record.HandledAt.Format(time.DateTime)
	}
	switch record.TargetType {
	case reports.TargetTopic:
		topic := batchMaps.TopicMap[record.TargetId]
		if topic.Id == 0 {
			return ModerationReportItem{}, false
		}
		item.Title = topic.Title
		item.TargetURL = urlconfig.PostDetail(topic.Id)
	case reports.TargetPost:
		post := batchMaps.PostMap[record.TargetId]
		if post == nil {
			return ModerationReportItem{}, false
		}
		topicID := record.TopicId
		if topicID == 0 {
			topicID = post.TopicId
		}
		topic := batchMaps.TopicMap[topicID]
		if topic.Id == 0 {
			return ModerationReportItem{}, false
		}
		item.Title = topic.Title
		item.Excerpt = post.Content
		item.TargetURL = urlconfig.PostDetailAt(topicID, post.PostNo)
	}
	if item.Title == "" {
		item.Title = fmt.Sprintf("#%d", record.TargetId)
	}
	return item, true
}

func appendUniqueUint64(items []uint64, item uint64) []uint64 {
	if item == 0 {
		return items
	}
	if slices.Contains(items, item) {
		return items
	}
	return append(items, item)
}

type TopicDiscussionReq struct {
	TopicID uint64 `json:"topicId" validate:"required"`
	Action  string `json:"action" validate:"required,oneof=close reopen takeOver"`
}

func UpdateTopicDiscussion(req component.BetterRequest[TopicDiscussionReq]) component.Response {
	err := topicservice.ChangeDiscussion(req.UserId, req.Params.TopicID, req.Params.Action)
	return topicActionResponse(err)
}

func topicActionResponse(err error) component.Response {
	switch {
	case err == nil:
		return component.SuccessResponse(true)
	case errors.Is(err, gorm.ErrRecordNotFound):
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	case errors.Is(err, topicservice.ErrDiscussionDenied):
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	case errors.Is(err, topicservice.ErrVersionConflict):
		return component.FailResponseCode(component.MessageAttachmentConflict, nil)
	default:
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
}

type QuestionActionReq struct {
	TopicID uint64 `json:"topicId" validate:"required"`
	Action  string `json:"action" validate:"required,oneof=accept revoke"`
	PostID  uint64 `json:"postId" validate:"required"`
}

func UpdateQuestion(req component.BetterRequest[QuestionActionReq]) component.Response {
	p := req.Params
	err := topicservice.ChangeQuestion(req.UserId, p.TopicID, p.PostID, p.Action)
	if err == nil {
		eventbus.Publish(context.Background(), &eventhandlers.PostUpdatedEvent{TopicID: p.TopicID})
	}
	return topicActionResponse(err)
}
