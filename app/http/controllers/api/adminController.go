package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/bundles/buildinfo"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/outbound"
	"github.com/leancodebox/GooseForum/app/bundles/pageutil"
	"github.com/leancodebox/GooseForum/app/datastruct"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/models/forum/fileUsage"
	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
	"github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/optRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accessadminservice"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/accountrestrictionservice"
	"github.com/leancodebox/GooseForum/app/service/adminpolicyservice"
	"github.com/leancodebox/GooseForum/app/service/attachmentservice"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/cluster"
	"github.com/leancodebox/GooseForum/app/service/contentmoderationservice"
	"github.com/leancodebox/GooseForum/app/service/httpnotifyservice"
	"github.com/leancodebox/GooseForum/app/service/imageuploadservice"
	"github.com/leancodebox/GooseForum/app/service/mailservice"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/optlogger"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/registrationservice"
	"github.com/leancodebox/GooseForum/app/service/rolemanagementservice"
	"github.com/leancodebox/GooseForum/app/service/searchservice"
	"github.com/leancodebox/GooseForum/app/service/sensitivewordservice"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
	"github.com/leancodebox/GooseForum/app/service/usersearchservice"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

type TrafficOverviewReq struct {
	StartDate string `json:"startDate"` // YYYY-MM-DD
	EndDate   string `json:"endDate"`   // YYYY-MM-DD
}

type DailyTraffic struct {
	Date       string `json:"date"`
	RegCount   int64  `json:"regCount"`
	TopicCount int64  `json:"topicCount"`
	ReplyCount int64  `json:"replyCount"`
}

func GetTrafficOverview(req component.BetterRequest[TrafficOverviewReq]) component.Response {
	startDate := req.Params.StartDate
	endDate := req.Params.EndDate

	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}

	keys := []dailyStats.StatType{
		dailyStats.StatTypeRegCount,
		dailyStats.StatTypeTopicCount,
		dailyStats.StatTypeReplyCount,
	}

	stats, err := dailyStats.GetStatsInRange(keys, startDate, endDate)
	if err != nil {
		return component.FailResponseCode(component.MessageAdminStatsFetchFailed, nil)
	}

	// 按日期分组
	dailyMap := make(map[string]*DailyTraffic)

	// 初始化日期范围内的每一天
	curr, _ := time.Parse("2006-01-02", startDate)
	end, _ := time.Parse("2006-01-02", endDate)
	for !curr.After(end) {
		d := curr.Format("2006-01-02")
		dailyMap[d] = &DailyTraffic{Date: d}
		curr = curr.AddDate(0, 0, 1)
	}

	for _, s := range stats {
		dateStr := s.StatDate.Format("2006-01-02")
		if item, ok := dailyMap[dateStr]; ok {
			switch dailyStats.StatType(s.StatKey) {
			case dailyStats.StatTypeRegCount:
				item.RegCount = s.StatValue
			case dailyStats.StatTypeTopicCount:
				item.TopicCount = s.StatValue
			case dailyStats.StatTypeReplyCount:
				item.ReplyCount = s.StatValue
			}
		}
	}

	// 转换为数组并排序
	var result []*DailyTraffic
	curr, _ = time.Parse("2006-01-02", startDate)
	for !curr.After(end) {
		d := curr.Format("2006-01-02")
		result = append(result, dailyMap[d])
		curr = curr.AddDate(0, 0, 1)
	}

	return component.SuccessResponse(result)
}

type AdminUserLookupReq struct {
	Query string `json:"query"`
	ByID  bool   `json:"byId"`
	Limit int    `json:"limit"`
}

func AdminUserLookup(req component.BetterRequest[AdminUserLookupReq]) component.Response {
	term := strings.TrimSpace(req.Params.Query)
	if term == "" || utf8.RuneCountInString(term) > 128 {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	scope := users.AdminNameSearch
	if req.Params.ByID {
		id, err := strconv.ParseUint(term, 10, 64)
		if err != nil || id == 0 {
			return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
		}
		term = strconv.FormatUint(id, 10)
		scope = users.AdminIDSearch
	}
	limit := req.Params.Limit
	if limit <= 0 || limit > 20 {
		limit = 20
	}
	hits, err := usersearchservice.Search(req.GinContext.Request.Context(), term, scope, 0, limit)
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(hits)
}

type UserListReq struct {
	TrustLevel *int16 `json:"trustLevel"`
	Username   string `json:"username"`
	UserId     uint64 `json:"userId"`
	Email      string `json:"email"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
}

type UserItem struct {
	Nickname          string                              `json:"nickname"`
	TrustLevel        int16                               `json:"trustLevel"`
	RestrictionStatus string                              `json:"restrictionStatus"`
	RestrictionUntil  *time.Time                          `json:"restrictionUntil"`
	RestrictionReason string                              `json:"restrictionReason"`
	UserId            uint64                              `json:"userId"`
	Username          string                              `json:"username"`
	AvatarUrl         string                              `json:"avatarUrl"`
	Email             string                              `json:"email"`
	Validate          int8                                `json:"validate"`
	Prestige          int64                               `json:"prestige"`
	RoleList          []datastruct.Option[string, uint64] `json:"roleList"`
	RoleId            uint64                              `json:"roleId,omitempty"`
	CreateTime        string                              `json:"createTime"`
	LastActiveTime    string                              `json:"lastActiveTime"`
	Badges            []badgeservice.UserBadge            `json:"badges"`
}

func UserList(req component.BetterRequest[UserListReq]) component.Response {
	var pageData = users.Page(users.PageQuery{
		TrustLevel: req.Params.TrustLevel,
		Page:       req.Params.Page,
		PageSize:   req.Params.PageSize,
		Username:   req.Params.Username,
		UserId:     req.Params.UserId,
		Email:      req.Params.Email,
	})

	userIds := lo.Map(pageData.Data, func(item users.EntityComplete, _ int) uint64 {
		return item.Id
	})
	usList := userStatistics.GetByUserIds(userIds)
	usMap := lo.KeyBy(usList, func(v *userStatistics.Entity) uint64 {
		return v.UserId
	})
	roleEntityList := role.AllEffective()
	roleMap := lo.KeyBy(roleEntityList, func(v *role.Entity) uint64 {
		return v.Id
	})
	list := lo.Map(pageData.Data, func(t users.EntityComplete, _ int) UserItem {
		var roleList []datastruct.Option[string, uint64]
		if roleEntity, ok := roleMap[t.RoleId]; ok {
			roleList = append(roleList, datastruct.Option[string, uint64]{
				Name:  roleEntity.RoleName,
				Value: roleEntity.Id,
			})
		}
		LastActiveTime := t.CreatedAt.Format(time.DateTime)
		if usItem, ok := usMap[t.Id]; ok {
			LastActiveTime = usItem.LastActiveTime.Format(time.DateTime)
		}
		return UserItem{
			TrustLevel:        int16(t.TrustLevel),
			RestrictionStatus: t.EffectiveRestriction(time.Now()),
			RestrictionUntil:  t.RestrictionUntil,
			RestrictionReason: t.RestrictionReason,
			UserId:            t.Id,
			AvatarUrl:         t.GetWebAvatarUrl(),
			Username:          t.Username,
			Nickname:          t.Nickname,
			Email:             t.Email,
			Validate:          t.IsActivated,
			Prestige:          t.Prestige,
			RoleList:          roleList,
			RoleId:            t.RoleId,
			CreateTime:        t.CreatedAt.Format(time.DateTime),
			LastActiveTime:    LastActiveTime,
			Badges:            badgeservice.GetUserBadges(t.Id),
		}
	})
	return component.SuccessPage(
		list,
		pageData.Page,
		pageData.PageSize,
		pageData.Total,
	)
}

type EditUserReq struct {
	UserId            uint64     `json:"userId"`
	Validate          int8       `json:"validate"`
	RoleId            uint64     `json:"roleId"`
	RestrictionStatus string     `json:"restrictionStatus"`
	RestrictionUntil  *time.Time `json:"restrictionUntil"`
	RestrictionReason string     `json:"restrictionReason"`
}

func EditUser(req component.BetterRequest[EditUserReq]) component.Response {
	params := req.Params
	user, err := users.Get(params.UserId)
	if err != nil || user.Id == 0 {
		return component.FailResponseCode(component.MessageAdminTargetUserFetchFailed, nil)
	}
	changes := make([]string, 0, 3)
	oldStatus := user.EffectiveRestriction(time.Now())
	oldActivated := user.IsActivated
	oldRoleID := user.RoleId
	if oldStatus != params.RestrictionStatus {
		changes = append(changes, "status")
	}
	if user.IsActivated != params.Validate {
		changes = append(changes, "activation")
	}
	if user.RoleId != params.RoleId {
		changes = append(changes, "role")
	}
	if params.RestrictionStatus == "" {
		return component.FailResponseCode("admin.restriction.invalid", nil)
	}
	if err := accountrestrictionservice.Edit(req.UserId, accountrestrictionservice.Change{UserId: params.UserId, Status: params.RestrictionStatus, Until: params.RestrictionUntil, Reason: params.RestrictionReason, RoleId: params.RoleId, Validate: params.Validate}); err != nil {
		if errors.Is(err, accountrestrictionservice.ErrProtected) {
			return component.FailResponseCode("admin.restriction.protected", nil)
		}
		if errors.Is(err, accountrestrictionservice.ErrInvalid) {
			return component.FailResponseCode("admin.restriction.invalid", nil)
		}
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	if len(changes) > 0 {
		optlogger.UserOptCode(req.UserId, optlogger.EditUser, user.Id, "admin.opt.user.updated", optlogger.MessageParams{
			"userId":               user.Id,
			"changes":              changes,
			"oldRestrictionStatus": oldStatus,
			"newRestrictionStatus": params.RestrictionStatus,
			"oldActivated":         oldActivated,
			"newActivated":         params.Validate,
			"oldRoleId":            oldRoleID,
			"newRoleId":            params.RoleId,
			"changedFields":        strings.Join(changes, ", "),
		})
	}
	return component.SuccessResponseCode("success", component.MessageOperationSuccess, nil)
}

type TopicsListReq struct {
	Page             int    `form:"page"`
	PageSize         int    `form:"pageSize"`
	Search           string `form:"search"`
	UserId           uint64 `form:"userId"`
	ModerationStatus string `json:"moderationStatus"`
	CategoryId       uint64 `json:"categoryId"`
}

type TopicAdminBaseVo struct {
	ModerationStatus  string     `json:"moderationStatus"`
	ModerationReason  string     `json:"moderationReason"`
	ModerationVersion uint64     `json:"moderationVersion"`
	ModeratedAt       *time.Time `json:"moderatedAt"`

	Id            uint64   `json:"id"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	CategoryId    []uint64 `json:"categoryId"`
	UserId        uint64   `json:"userId"`
	TopicStatus   int8     `json:"topicStatus"`
	ProcessStatus int8     `json:"processStatus"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
	Deleted       bool     `json:"deleted"`
}

type TopicInfoAdminVo struct {
	Nickname string `json:"nickname"`
	TopicAdminBaseVo
	Username      string `json:"username"`
	UserAvatarUrl string `json:"userAvatarUrl"`
	ViewCount     uint64 `json:"viewCount"`
	ReplyCount    uint64 `json:"replyCount"`
	LikeCount     uint64 `json:"likeCount"`
	PinWeight     int    `json:"pinWeight"`
}

type TopicSourceReq struct {
	TopicId uint64 `json:"topicId" validate:"required"`
}

type TopicSourceVo struct {
	TopicAdminBaseVo
	Content string `json:"content"`
}

func TopicsList(req component.BetterRequest[TopicsListReq]) component.Response {
	param := req.Params
	pageData := topics.PageForAdmin(topics.AdminPageQuery{Page: max(param.Page, 1), PageSize: param.PageSize, Search: param.Search, UserId: param.UserId, ModerationStatus: param.ModerationStatus, CategoryId: param.CategoryId})
	userIds := lo.Map(pageData.Data, func(t topics.Entity, _ int) uint64 {
		return t.UserId
	})
	userMap := users.GetMapByIds(userIds)
	return component.SuccessResponse(component.Page[TopicInfoAdminVo]{
		List: lo.Map(pageData.Data, func(t topics.Entity, _ int) TopicInfoAdminVo {
			username := ""
			nickname := ""
			userAvatarUrl := ""
			if user := userMap[t.UserId]; user != nil {
				username = user.Username
				nickname = user.Nickname
				userAvatarUrl = user.GetWebAvatarUrl()
			}
			return TopicInfoAdminVo{
				ModerationStatus: t.ModerationStatus, ModerationReason: t.ModerationReason, ModerationVersion: t.ModerationVersion, ModeratedAt: t.ModeratedAt,
				Id:            t.Id,
				Title:         t.Title,
				Description:   t.Excerpt,
				CategoryId:    t.CategoryIds,
				UserId:        t.UserId,
				TopicStatus:   t.Status,
				ProcessStatus: t.ProcessStatus,
				CreatedAt:     t.CreatedAt.Format(time.DateTime),
				UpdatedAt:     t.UpdatedAt.Format(time.DateTime),
				Deleted:       t.DeletedAt.Valid,
				Username:      username,
				UserAvatarUrl: userAvatarUrl,
				Nickname:      nickname,
				ViewCount:     t.ViewCount,
				ReplyCount:    t.ReplyCount,
				LikeCount:     t.LikeCount,
				PinWeight:     t.PinWeight,
			}
		}),
		Page:    pageData.Page,
		Size:    pageData.PageSize,
		HasNext: pageData.HasNext,
	})
}

func TopicSource(req component.BetterRequest[TopicSourceReq]) component.Response {
	topic := topics.GetForAdmin(req.Params.TopicId)
	if topic.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}
	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 {
		firstPost, _ = posts.GetByTopicPostNoAtOrAfter(topic.Id, 1)
	}

	return component.SuccessResponse(TopicSourceVo{
		ModerationStatus: topic.ModerationStatus, ModerationReason: topic.ModerationReason, ModerationVersion: topic.ModerationVersion, ModeratedAt: topic.ModeratedAt,
		Id:            topic.Id,
		Title:         topic.Title,
		Description:   topic.Excerpt,
		CategoryId:    topic.CategoryIds,
		UserId:        topic.UserId,
		TopicStatus:   topic.Status,
		ProcessStatus: topic.ProcessStatus,
		CreatedAt:     topic.CreatedAt.Format(time.DateTime),
		UpdatedAt:     topic.UpdatedAt.Format(time.DateTime),
		Deleted:       topic.DeletedAt.Valid,
		Content:       firstPost.Content,
	})
}

type EditTopicReq struct {
	TopicId       uint64 `json:"topicId" validate:"required"`
	ProcessStatus int8   `json:"processStatus" validate:"oneof=0 1"` // 0正常 1封禁
}

type EditTopicPinReq struct {
	TopicId   uint64 `json:"topicId" validate:"required"`
	PinWeight int    `json:"pinWeight" validate:"min=0,max=1000000"`
}

type EditTopicCategoriesReq struct {
	TopicId    uint64   `json:"topicId" validate:"required"`
	CategoryId []uint64 `json:"categoryId" validate:"min=1,max=3"`
}

type DeleteTopicReq struct {
	TopicId uint64 `json:"topicId" validate:"required"`
}

// EditTopic updates topic moderation status.
func EditTopic(req component.BetterRequest[EditTopicReq]) component.Response {
	topic := topics.Get(req.Params.TopicId)
	if topic.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}

	if topic.ProcessStatus == req.Params.ProcessStatus {
		return component.SuccessResponseCode("操作成功", component.MessageOperationSuccess, nil)
	}

	if err := topicservice.UpdateTopicProcessStatus(&topic, req.Params.ProcessStatus); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}

	// 记录操作日志
	statusCode := "unblocked"
	if req.Params.ProcessStatus == 1 {
		statusCode = "blocked"
	}
	optlogger.UserOptCode(req.UserId, optlogger.EditTopic, topic.Id, "admin.opt.topic.statusChanged", optlogger.MessageParams{
		"title":  topic.Title,
		"status": statusCode,
	})
	moderationservice.TopicStatusChanged(req.UserId, topic.Id, topic.Title, req.Params.ProcessStatus == 1)
	firstPost := posts.Get(topic.FirstPostId)
	if _, err := searchservice.BuildSingleTopicSearchDocument(&topic, &firstPost); err != nil {
		slog.Error("failed to rebuild topic search document", "topicId", topic.Id, "err", err)
	}
	hotdataserve.ClearTopicWriteCaches(true)
	return component.SuccessResponseCode("操作成功", component.MessageOperationSuccess, nil)
}

func DeleteTopic(req component.BetterRequest[DeleteTopicReq]) component.Response {
	topic := topics.Get(req.Params.TopicId)
	if topic.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}

	topic.ProcessStatus = 1
	firstPost := posts.Get(topic.FirstPostId)
	if _, err := searchservice.BuildSingleTopicSearchDocument(&topic, &firstPost); err != nil {
		slog.Error("failed to delete topic search document", "topicId", topic.Id, "err", err)
	}
	if err := topicservice.DeleteTopic(&topic); err != nil {
		return component.FailResponseCode(component.MessageAdminTopicDeleteFailed, nil)
	}
	hotdataserve.ClearTopicWriteCaches(true)
	optlogger.UserOptCode(req.UserId, optlogger.EditTopic, topic.Id, "admin.opt.topic.deleted", optlogger.MessageParams{
		"title": topic.Title,
	})
	return component.SuccessResponseCode("操作成功", component.MessageOperationSuccess, nil)
}

func EditTopicPin(req component.BetterRequest[EditTopicPinReq]) component.Response {
	topic := topics.Get(req.Params.TopicId)
	if topic.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}
	if topic.PinWeight == req.Params.PinWeight {
		return component.SuccessResponseCode("操作成功", component.MessageOperationSuccess, nil)
	}
	oldPinWeight := topic.PinWeight
	if err := topics.UpdatePinWeight(topic.Id, req.Params.PinWeight); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	hotdataserve.ClearTopicListCache()
	optlogger.UserOptCode(req.UserId, optlogger.EditTopic, topic.Id, "admin.opt.topic.pinWeightChanged", optlogger.MessageParams{
		"title":        topic.Title,
		"oldPinWeight": oldPinWeight,
		"pinWeight":    req.Params.PinWeight,
	})
	return component.SuccessResponseCode("操作成功", component.MessageOperationSuccess, nil)
}

// EditTopicCategories updates topic categories.
func EditTopicCategories(req component.BetterRequest[EditTopicCategoriesReq]) component.Response {
	categoryIds := lo.Uniq(req.Params.CategoryId)
	if len(categoryIds) == 0 {
		return component.FailResponseCode(component.MessageAdminTopicCategoryRequired, nil)
	}
	if len(categoryIds) > 3 {
		return component.FailResponseCode(component.MessageAdminTopicCategoryTooMany, nil)
	}
	for _, categoryId := range categoryIds {
		if categoryId == 0 || category.Get(categoryId).Id == 0 {
			return component.FailResponseCode(component.MessageAdminCategoryNotFound, nil)
		}
	}

	topic := topics.Get(req.Params.TopicId)
	if topic.Id == 0 {
		return component.FailResponseCode(component.MessageTopicNotFound, nil)
	}
	actor, err := accesscontrol.Resolve(req.UserId)
	if err != nil {
		return component.FailResponseCode(component.MessagePermissionResolveFailed, nil)
	}
	everyone, err := accesscontrol.Resolve(0)
	if err != nil {
		return component.FailResponseCode(component.MessagePermissionResolveFailed, nil)
	}
	categoryIds, err = accesscontrol.ValidateTopicCategoryWrite(actor, everyone, accesscontrol.TopicCategoryWrite{Current: topic.CategoryIds, Next: categoryIds})
	if err != nil {
		if errors.Is(err, accesscontrol.ErrRestrictedCategorySingle) {
			return component.FailResponseCode(component.MessageTopicRestrictedSingle, nil)
		}
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}

	oldCategoryIds := append([]uint64(nil), topic.CategoryIds...)
	if err := topicservice.SaveTopicCategories(&topic, categoryIds); err != nil {
		slog.Error("failed to replace topic categories", "topicId", topic.Id, "categoryIds", categoryIds, "err", err)
		if errors.Is(err, accesscontrol.ErrRestrictedCategorySingle) {
			return component.FailResponseCode(component.MessageTopicRestrictedSingle, nil)
		}
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	optlogger.UserOptCode(req.UserId, optlogger.EditTopic, topic.Id, "admin.opt.topic.categoriesChanged", optlogger.MessageParams{
		"title":          topic.Title,
		"oldCategoryIds": oldCategoryIds,
		"categoryIds":    categoryIds,
	})
	firstPost := posts.Get(topic.FirstPostId)
	if _, err := searchservice.BuildSingleTopicSearchDocument(&topic, &firstPost); err != nil {
		slog.Error("failed to rebuild topic search document", "topicId", topic.Id, "err", err)
	}
	hotdataserve.ClearTopicWriteCaches(true)
	return component.SuccessResponseCode("操作成功", component.MessageOperationSuccess, nil)
}

type PermissionListReq struct {
}

func GetPermissionList(req component.BetterRequest[PermissionListReq]) component.Response {
	res := permission.BuildOptions(component.RequestLang(req.GinContext))
	return component.SuccessResponse(res)
}

type GetAllRoleItemReq struct {
}

func GetAllRoleItem(req component.BetterRequest[GetAllRoleItemReq]) component.Response {
	res := lo.Map(role.AllEffective(), func(t *role.Entity, _ int) datastruct.Option[string, uint64] {
		return datastruct.Option[string, uint64]{Name: t.RoleName, Label: t.RoleName, Value: t.Id}
	})
	return component.SuccessResponse(res)
}

type RoleListReq struct {
}

type RoleItem struct {
	RoleId      uint64           `json:"roleId"`
	RoleName    string           `json:"roleName"`
	Effective   int              `json:"effective"`
	Permissions []PermissionItem `json:"permissions"`
	CreateTime  string           `json:"createTime"`
}

type PermissionItem struct {
	Id   uint64 `json:"id"`
	Name string `json:"name"`
}

func RoleList(req component.BetterRequest[RoleListReq]) component.Response {
	lang := component.RequestLang(req.GinContext)
	pageData := role.Page(role.PageQuery{})
	roleIds := lo.Map(pageData.Data, func(t role.Entity, _ int) uint64 {
		return t.Id
	})
	rpGroup := make(map[uint64][]uint64)
	if len(roleIds) > 0 {
		rpGroup = rolePermissionRs.GetRsGroupByRoleIds(roleIds)
	}
	list := lo.Map(pageData.Data, func(t role.Entity, _ int) RoleItem {
		pList, ok := rpGroup[t.Id]
		permissionItemList := make([]PermissionItem, 0)
		if ok {
			permissionItemList = lo.Map(pList, func(t uint64, _ int) PermissionItem {
				p := permission.Enum(t)
				return PermissionItem{Id: p.Id(), Name: p.LocalizedName(lang)}
			})
		}
		return RoleItem{
			RoleId:      t.Id,
			RoleName:    t.RoleName,
			Effective:   t.Effective,
			Permissions: permissionItemList,
			CreateTime:  t.CreatedAt.Format(time.DateTime),
		}
	})

	return component.SuccessPage(
		list,
		pageData.Page,
		pageData.PageSize,
		pageData.Total,
	)
}

type RoleSaveReq struct {
	Id          uint     `json:"id"`
	RoleName    string   `json:"roleName" validate:"required"`
	Permissions []uint64 `json:"permissions" validate:"required,min=1,max=100"`
}

func RoleSave(req component.BetterRequest[RoleSaveReq]) component.Response {
	if err := rolemanagementservice.Save(req.UserId, uint64(req.Params.Id), req.Params.RoleName, req.Params.Permissions); err != nil {
		return roleMutationError(err)
	}
	return component.SuccessResponse(true)
}

type RoleSaveDel struct {
	Id uint `json:"id"`
}

func RoleDel(req component.BetterRequest[RoleSaveDel]) component.Response {
	if err := rolemanagementservice.Delete(req.UserId, uint64(req.Params.Id)); err != nil {
		return roleMutationError(err)
	}
	return component.SuccessResponse(true)
}

type OptRecordPageReq struct {
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	OptUserId  uint64 `json:"optUserId"`
	OptType    int    `json:"optType"`
	TargetType int    `json:"targetType"`
	TargetId   int    `json:"targetId"`
}

func OptRecordPage(req component.BetterRequest[OptRecordPageReq]) component.Response {
	pageData, err := optRecord.Page(optRecord.PageQuery{
		Page:       req.Params.Page,
		PageSize:   pageutil.BoundPageSizeWithRange(req.Params.PageSize, 10, 50),
		OptUserId:  req.Params.OptUserId,
		OptType:    req.Params.OptType,
		TargetType: req.Params.TargetType,
		TargetId:   req.Params.TargetId,
	})
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessPage(pageData.Data,
		pageData.Page,
		pageData.PageSize,
		pageData.Total,
	)
}

type FileResourcePageReq struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

type FileResourceItem struct {
	filedata.FileResource
	UploaderUsername string `json:"uploaderUsername"`
}

func FileResourcePage(req component.BetterRequest[FileResourcePageReq]) component.Response {
	pageData := filedata.FileResourcePage(req.Params.Page, pageutil.BoundPageSizeWithRange(req.Params.PageSize, 10, 50))
	userIDs := lo.Map(pageData.List, func(item filedata.FileResource, _ int) uint64 {
		return item.UserId
	})
	userMap := users.GetMapByIds(userIDs)
	return component.SuccessPage(
		lo.Map(pageData.List, func(item filedata.FileResource, _ int) FileResourceItem {
			username := ""
			if user := userMap[item.UserId]; user != nil {
				username = user.Username
			}
			return FileResourceItem{FileResource: item, UploaderUsername: username}
		}),
		pageData.Page,
		pageData.PageSize,
		pageData.Total,
	)
}

type CategoryListReq struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

type CategoryItem struct {
	Id            uint64                  `json:"id"`
	Category      string                  `json:"category"`
	Desc          string                  `json:"desc"`
	Icon          string                  `json:"icon"`
	Color         string                  `json:"color"`
	Slug          string                  `json:"slug"`
	CategoryType  category.Type           `json:"categoryType"`
	AutoCloseDays int                     `json:"autoCloseDays"`
	Sort          int                     `json:"sort"`
	Moderators    []CategoryModeratorItem `json:"moderators"`
}

type CategoryModeratorItem struct {
	Nickname  string `json:"nickname"`
	Id        uint64 `json:"id"`
	UserId    uint64 `json:"userId"`
	Username  string `json:"username"`
	AvatarUrl string `json:"avatarUrl"`
	Status    int    `json:"status"`
}

// GetCategoryList 获取分类列表
func GetCategoryList(req component.BetterRequest[CategoryListReq]) component.Response {
	categories := category.All()
	categoryIds := lo.Map(categories, func(item *category.Entity, _ int) uint64 {
		return item.Id
	})
	moderatorList := moderators.GetByCategoryIds(categoryIds)
	moderatorUserIds := lo.Uniq(lo.Map(moderatorList, func(item *moderators.Entity, _ int) uint64 {
		return item.UserId
	}))
	userMap := users.GetMapByIds(moderatorUserIds)
	moderatorGroup := lo.GroupBy(moderatorList, func(item *moderators.Entity) uint64 {
		return item.ScopeId
	})

	return component.SuccessResponse(lo.Map(categories, func(t *category.Entity, _ int) CategoryItem {
		return CategoryItem{
			Id:            t.Id,
			Category:      t.Name,
			Desc:          t.Desc,
			Icon:          t.Icon,
			Color:         t.Color,
			Slug:          t.Slug,
			CategoryType:  t.CategoryType,
			AutoCloseDays: t.AutoCloseDays,
			Sort:          t.Sort,
			Moderators:    buildCategoryModeratorItems(moderatorGroup[t.Id], userMap),
		}
	}))
}

func buildCategoryModeratorItems(moderatorList []*moderators.Entity, userMap map[uint64]*users.EntityComplete) []CategoryModeratorItem {
	return lo.Map(moderatorList, func(item *moderators.Entity, _ int) CategoryModeratorItem {
		user := userMap[item.UserId]
		username := ""
		nickname := ""
		avatarURL := ""
		if user != nil {
			username = user.Username
			nickname = user.Nickname
			avatarURL = user.GetWebAvatarUrl()
		}
		return CategoryModeratorItem{
			Id:        item.Id,
			UserId:    item.UserId,
			Username:  username,
			AvatarUrl: avatarURL,
			Nickname:  nickname,
			Status:    item.Status,
		}
	})
}

// lookupUserID accepts existing numeric requests and decimal strings from search results.
type lookupUserID uint64

func (id *lookupUserID) UnmarshalJSON(raw []byte) error {
	var value json.Number
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	parsed, err := strconv.ParseUint(string(value), 10, 64)
	if err == nil {
		*id = lookupUserID(parsed)
	}
	return err
}

type AddCategoryModeratorReq struct {
	CategoryId uint64       `json:"categoryId" validate:"required"`
	UserId     lookupUserID `json:"userId"`
	Username   string       `json:"username"`
}

type ModeratorUserReq struct {
	UserId   lookupUserID `json:"userId"`
	Username string       `json:"username"`
}

func resolveModeratorUser(id uint64, username string) (users.EntityComplete, bool) {
	if id != 0 {
		user, err := users.Get(id)
		return user, err == nil && user.Id != 0
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return users.EntityComplete{}, false
	}
	user, err := users.GetByUsername(username)
	return user, err == nil && user.Id != 0
}

func AddCategoryModerator(req component.BetterRequest[AddCategoryModeratorReq]) component.Response {
	categoryEntity := category.Get(req.Params.CategoryId)
	if categoryEntity.Id == 0 {
		return component.FailResponseCode(component.MessageAdminCategoryNotFound, nil)
	}
	if req.Params.UserId == 0 && strings.TrimSpace(req.Params.Username) == "" {
		return component.FailResponseCode(component.MessageAdminModeratorUserRequired, nil)
	}
	user, ok := resolveModeratorUser(uint64(req.Params.UserId), req.Params.Username)
	if !ok {
		return component.FailResponseCode(component.MessageAdminModeratorUserNotFound, nil)
	}

	entity := moderators.GetByUserScope(user.Id, moderators.ScopeCategory, categoryEntity.Id)
	entity.UserId = user.Id
	entity.ScopeType = moderators.ScopeCategory
	entity.ScopeId = categoryEntity.Id
	entity.Status = moderators.StatusEnabled
	if entity.CreatedBy == 0 {
		entity.CreatedBy = req.UserId
	}
	if err := moderators.Save(&entity); err != nil {
		slog.Error("save category moderator failed", "categoryId", categoryEntity.Id, "userId", user.Id, "err", err)
		return component.FailResponse()
	}
	moderationservice.Invalidate()
	optlogger.UserOptCode(req.UserId, optlogger.EditCategory, categoryEntity.Id, "admin.opt.category.moderatorAdded", optlogger.MessageParams{
		"categoryId":   categoryEntity.Id,
		"categoryName": categoryEntity.Name,
		"userId":       user.Id,
		"username":     user.Username,
	})
	return component.SuccessResponse(true)
}

func GetGlobalModeratorList(req component.BetterRequest[struct{}]) component.Response {
	moderatorList := moderators.GetByScope(moderators.ScopeGlobal, 0)
	moderatorUserIds := lo.Uniq(lo.Map(moderatorList, func(item *moderators.Entity, _ int) uint64 {
		return item.UserId
	}))
	userMap := users.GetMapByIds(moderatorUserIds)
	return component.SuccessResponse(buildCategoryModeratorItems(moderatorList, userMap))
}

func AddGlobalModerator(req component.BetterRequest[ModeratorUserReq]) component.Response {
	if req.Params.UserId == 0 && strings.TrimSpace(req.Params.Username) == "" {
		return component.FailResponseCode(component.MessageAdminModeratorUserRequired, nil)
	}
	user, ok := resolveModeratorUser(uint64(req.Params.UserId), req.Params.Username)
	if !ok {
		return component.FailResponseCode(component.MessageAdminModeratorUserNotFound, nil)
	}
	entity := moderators.GetByUserScope(user.Id, moderators.ScopeGlobal, 0)
	entity.UserId = user.Id
	entity.ScopeType = moderators.ScopeGlobal
	entity.ScopeId = 0
	entity.Status = moderators.StatusEnabled
	if entity.CreatedBy == 0 {
		entity.CreatedBy = req.UserId
	}
	if err := moderators.Save(&entity); err != nil {
		slog.Error("save global moderator failed", "userId", user.Id, "err", err)
		return component.FailResponse()
	}
	moderationservice.Invalidate()
	return component.SuccessResponse(true)
}

func DeleteGlobalModerator(req component.BetterRequest[struct {
	Id uint64 `json:"id" validate:"required"`
}]) component.Response {
	entity := moderators.Get(req.Params.Id)
	if entity.Id == 0 || entity.ScopeType != moderators.ScopeGlobal {
		return component.FailResponseCode(component.MessageAdminModeratorNotFound, nil)
	}
	if err := moderators.Delete(&entity); err != nil {
		slog.Error("delete global moderator failed", "moderatorId", entity.Id, "err", err)
		return component.FailResponse()
	}
	moderationservice.Invalidate()
	return component.SuccessResponse(true)
}

func DeleteCategoryModerator(req component.BetterRequest[struct {
	Id uint64 `json:"id" validate:"required"`
}]) component.Response {
	entity := moderators.Get(req.Params.Id)
	if entity.Id == 0 || entity.ScopeType != moderators.ScopeCategory {
		return component.FailResponseCode(component.MessageAdminModeratorNotFound, nil)
	}
	categoryEntity := category.Get(entity.ScopeId)
	if err := moderators.Delete(&entity); err != nil {
		slog.Error("delete category moderator failed", "moderatorId", entity.Id, "err", err)
		return component.FailResponse()
	}
	moderationservice.Invalidate()
	optlogger.UserOptCode(req.UserId, optlogger.EditCategory, entity.ScopeId, "admin.opt.category.moderatorRemoved", optlogger.MessageParams{
		"categoryId":   entity.ScopeId,
		"categoryName": categoryEntity.Name,
		"userId":       entity.UserId,
	})
	return component.SuccessResponse(true)
}

type CategorySaveReq struct {
	Id            uint64         `json:"id"`
	Category      string         `json:"category" validate:"required"`
	Desc          string         `json:"desc"`
	Icon          string         `json:"icon"`
	Color         string         `json:"color"`
	Slug          string         `json:"slug"`
	CategoryType  *category.Type `json:"categoryType" validate:"omitempty,oneof=0 1"`
	AutoCloseDays *int           `json:"autoCloseDays" validate:"omitempty,min=0,max=36500"`
	Sort          int            `json:"sort"`
}

// SaveCategory 保存分类
func SaveCategory(req component.BetterRequest[CategorySaveReq]) component.Response {
	if len(strings.TrimSpace(req.Params.Category)) == 0 {
		return component.FailResponseCode(component.MessageAdminCategoryRequired, nil)
	}

	entity := category.Entity{
		Id: req.Params.Id, Name: req.Params.Category, Desc: req.Params.Desc,
		Icon: req.Params.Icon, Color: req.Params.Color, Slug: req.Params.Slug, Sort: req.Params.Sort,
	}
	if err := accessadminservice.SaveCategoryWithDefaults(&entity, entity.Id == 0, req.Params.CategoryType, req.Params.AutoCloseDays); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return component.FailResponseCode(component.MessageAdminCategoryDataNotFound, nil)
		}
		slog.Error("save category with access defaults failed", "categoryId", entity.Id, "err", err)
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	if err := hotdataserve.ClearCategoryCache(); err != nil {
		return configSaveResult(err)
	}
	return component.SuccessResponse(true)
}

// DeleteCategory 删除分类
func DeleteCategory(req component.BetterRequest[struct {
	Id uint64 `json:"id"`
}]) component.Response {
	entity := category.Get(req.Params.Id)
	if entity.Id == 0 {
		return component.FailResponseCode(component.MessageAdminCategoryNotFound, nil)
	}
	if category.Count() == 1 {
		return component.FailResponseCode(component.MessageAdminCategoryKeepOne, nil)
	}
	if topicCategoryIndex.GetOneByCategoryId(entity.Id).Id > 0 {
		return component.FailResponseCode(component.MessageAdminCategoryHasTopics, nil)
	}
	if err := accessadminservice.DeleteCategory(&entity); err != nil {
		slog.Error("delete category with access grants failed", "categoryId", entity.Id, "err", err)
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	if err := hotdataserve.ClearCategoryCache(); err != nil {
		return configSaveResult(err)
	}
	return component.SuccessResponse(true)
}

func GetFriendLinks(req component.BetterRequest[component.Null]) component.Response {
	res := hotdataserve.GetFriendLinksConfigCache()
	normalizeFriendLinks(res)
	return component.SuccessResponse(res)
}

type SaveFriendLinksReq struct {
	LinksInfo []pageConfig.FriendLinksGroup `json:"linksInfo" binding:"required"`
}

// SaveFriendLinks 保存友情链接
func SaveFriendLinks(req component.BetterRequest[SaveFriendLinksReq]) component.Response {
	normalizeFriendLinks(req.Params.LinksInfo)
	return savePageConfig(pageConfig.FriendShipLinks, req.Params.LinksInfo)
}

func normalizeFriendLinks(groups []pageConfig.FriendLinksGroup) {
	for i := range groups {
		if groups[i].Links == nil {
			groups[i].Links = []pageConfig.LinkItem{}
		}
	}
}

// GetSponsors 获取赞助商配置
func GetSponsors(req component.BetterRequest[component.Null]) component.Response {
	res := hotdataserve.SponsorsConfigCache()
	fillSponsorsConfigDefaults(&res)
	return component.SuccessResponse(res)
}

type SaveSponsorsReq struct {
	SponsorsInfo *pageConfig.SponsorsConfig `json:"sponsorsInfo" binding:"required"`
}

// SaveSponsors 保存赞助商配置
func SaveSponsors(req component.BetterRequest[SaveSponsorsReq]) component.Response {
	config := *req.Params.SponsorsInfo
	fillSponsorsConfigDefaults(&config)
	return savePageConfig(pageConfig.SponsorsPage, config)
}

func fillSponsorsConfigDefaults(config *pageConfig.SponsorsConfig) {
	defaultConfig := defaultconfig.GetDefaultSponsorsConfig()
	if config.Sponsors.Level0 == nil {
		config.Sponsors.Level0 = []pageConfig.SponsorItem{}
	}
	if config.Sponsors.Level1 == nil {
		config.Sponsors.Level1 = []pageConfig.SponsorItem{}
	}
	if config.Sponsors.Level2 == nil {
		config.Sponsors.Level2 = []pageConfig.SponsorItem{}
	}
	if config.Sponsors.Level3 == nil {
		config.Sponsors.Level3 = []pageConfig.SponsorItem{}
	}
	if config.Content.Title == "" {
		config.Content.Title = defaultConfig.Content.Title
	}
	if config.Content.Description == "" {
		config.Content.Description = defaultConfig.Content.Description
	}
	if config.Contact.Title == "" {
		config.Contact.Title = defaultConfig.Contact.Title
	}
	if config.Contact.Description == "" {
		config.Contact.Description = defaultConfig.Contact.Description
	}
	if config.Contact.ButtonText == "" {
		config.Contact.ButtonText = defaultConfig.Contact.ButtonText
	}
	if config.Contact.ButtonLink == "" {
		config.Contact.ButtonLink = defaultConfig.Contact.ButtonLink
	}
	if config.Rules == nil {
		config.Rules = defaultConfig.Rules
	}
}

func GetRegistrationAgreements(req component.BetterRequest[component.Null]) component.Response {
	return component.SuccessResponse(component.DataMap{
		"agreements":    hotdataserve.EditableRegistrationAgreements(),
		"defaultLocale": i18n.Normalize(hotdataserve.GetSiteSettingsConfigCache().DefaultLocale),
	})
}

type saveAgreementReq struct {
	Locale   string                `json:"locale"`
	Kind     string                `json:"kind" validate:"oneof=terms privacy"`
	Document *pageConfig.Agreement `json:"document" validate:"required"`
}

func SaveRegistrationAgreement(req component.BetterRequest[saveAgreementReq]) component.Response {
	p := req.Params
	if !slices.Contains(i18n.SupportedLocales, p.Locale) || (strings.TrimSpace(p.Document.Body) != "" && strings.TrimSpace(p.Document.Title) == "") {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	if err := pageConfig.SaveAgreement(p.Locale, p.Kind, *p.Document); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return pageConfigSaved()
}

// GetSiteSettings 获取站点设置
func GetSiteSettings(req component.BetterRequest[component.Null]) component.Response {

	res := hotdataserve.GetSiteSettingsConfigCache()
	res.DefaultLocale = i18n.Normalize(res.DefaultLocale)
	return component.SuccessResponse(struct {
		pageConfig.SiteSettingsConfig
		BuiltinAvatarFiles []string `json:"builtinAvatarFiles"`
	}{res, pageConfig.BuiltinAvatarFiles()})
}

func ClusterNodes(req component.BetterRequest[component.Null]) component.Response {
	req.GinContext.Header("Cache-Control", "no-store")
	return component.SuccessResponse(cluster.Nodes(req.GinContext.Request.Context()))
}

func ServerVersion(req component.BetterRequest[component.Null]) component.Response {
	return component.SuccessResponse(buildinfo.Get())
}

type SaveSiteSettingsReq struct {
	Settings *pageConfig.SiteSettingsConfig `json:"settings" binding:"required"`
}

// SaveSiteSettings 保存站点设置
func SaveSiteSettings(req component.BetterRequest[SaveSiteSettingsReq]) component.Response {
	settings := *req.Params.Settings
	if settings.DefaultLocale != "" && !slices.Contains(i18n.SupportedLocales, settings.DefaultLocale) {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	var files []string
	builtins := pageConfig.BuiltinAvatarFiles()
	if settings.AvatarPool != nil {
		settings.DefaultAvatarFile = ""
		enabled := false
		seen := make(map[string]bool)
		for _, option := range settings.AvatarPool {
			if seen[option.File] || option.File == "" {
				return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
			}
			seen[option.File] = true
			enabled = enabled || option.Enabled
			if !slices.Contains(builtins, option.File) {
				files = append(files, option.File)
			}
		}
		if !settings.DisableDefaultAvatar && !enabled {
			return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
		}
	} else if settings.DefaultAvatarFile != "" {
		files = append(files, settings.DefaultAvatarFile)
	}
	valid, err := fileUsage.AllAdminUploads(files)
	if err != nil {
		return component.FailResponseError(err)
	}
	if !valid {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	ctx := context.Background()
	if req.GinContext != nil {
		ctx = req.GinContext.Request.Context()
	}
	if len(files) > 0 {
		// Stored avatars may predate the WebP requirement. Validate only additions.
		previous := hotdataserve.GetSiteSettingsConfigCache()
		existing := map[string]bool{previous.DefaultAvatarFile: true}
		for _, option := range previous.AvatarPool {
			existing[option.File] = true
		}
		for _, key := range files {
			if !existing[key] {
				if err := imageuploadservice.ValidateDefaultAvatar(ctx, key); err != nil {
					return component.FailResponseError(err)
				}
			}
		}
	}
	if err := pageConfig.SaveSiteConfig(settings); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return pageConfigSaved()
}

func GetSiteChrome(req component.BetterRequest[component.Null]) component.Response {
	config := hotdataserve.GetSiteChromeConfigCache()
	return component.SuccessResponse(config)
}

type SaveSiteChromeReq struct {
	Settings *pageConfig.SiteChromeConfig `json:"settings" binding:"required"`
}

func SaveSiteChrome(req component.BetterRequest[SaveSiteChromeReq]) component.Response {
	return savePageConfig(pageConfig.SiteChrome, req.Params.Settings)
}

func GetSiteTheme(req component.BetterRequest[component.Null]) component.Response {
	return component.SuccessResponse(themeservice.LoadConfig())
}

type SaveSiteThemeReq struct {
	Settings *pageConfig.SiteThemeConfig `json:"settings" binding:"required"`
}

func SaveSiteTheme(req component.BetterRequest[SaveSiteThemeReq]) component.Response {
	return updateSiteTheme(func(config *pageConfig.SiteThemeConfig) bool {
		config.Prepublish = &pageConfig.SiteThemePrepublish{
			Enabled:   req.Params.Settings.Enabled,
			Themes:    themeservice.CloneDefinitions(req.Params.Settings.Themes),
			UpdatedAt: time.Now().Format(time.RFC3339),
		}
		return true
	})
}

func PublishSiteTheme(req component.BetterRequest[component.Null]) component.Response {
	return updateSiteTheme(func(config *pageConfig.SiteThemeConfig) bool {
		if config.Prepublish == nil {
			return false
		}
		config.Enabled = config.Prepublish.Enabled
		config.Themes = themeservice.CloneDefinitions(config.Prepublish.Themes)
		config.PublishedAt = time.Now().Format(time.RFC3339)
		config.Prepublish = nil
		return true
	})
}

func updateSiteTheme(edit func(*pageConfig.SiteThemeConfig) bool) component.Response {
	config, changed, err := pageConfig.EditConfig(pageConfig.SiteTheme, themeservice.Defaults(), func(config *pageConfig.SiteThemeConfig) bool {
		changed := edit(config)
		*config = themeservice.NormalizeConfig(*config)
		return changed
	})
	if err != nil {
		return configSaveResult(err)
	}
	if changed {
		if response := pageConfigSaved(); response.Data.Code != component.SUCCESS {
			return response
		}
	}
	return component.SuccessResponse(config)
}

// GetMailSettings 获取邮件设置
func GetMailSettings(req component.BetterRequest[component.Null]) component.Response {
	// 获取当前站点设置

	emailSettings := hotdataserve.GetMailSettingsConfigCache()
	if emailSettings.Interaction == nil {
		emailSettings.Interaction = pageConfig.DefaultInteraction()
	}
	usage, err := notificationmail.Usage(time.Now())
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(struct {
		pageConfig.MailSettingsConfig
		Used int `json:"dailyUsed"`
	}{emailSettings, usage})
}

type SaveMailSettingsReq struct {
	Settings *pageConfig.MailSettingsConfig `json:"settings" binding:"required"`
}

// SaveMailSettings 保存邮件设置
func SaveMailSettings(req component.BetterRequest[SaveMailSettingsReq]) component.Response {
	if req.Params.Settings == nil || !req.Params.Settings.PrepareInteraction(hotdataserve.GetMailSettingsConfigCache(), time.Now()) {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	return savePageConfig(pageConfig.EmailSettings, req.Params.Settings)
}

type TestMailConnectionReq struct {
	Settings  pageConfig.MailSettingsConfig `json:"settings" validate:"required"`
	TestEmail string                        `json:"testEmail" validate:"required,email"`
}

type TestMailConnectionResp struct {
	Success     bool                    `json:"success"`
	MessageCode component.MessageCode   `json:"messageCode"`
	Params      component.MessageParams `json:"params,omitempty"`
}

// TestMailConnection 测试邮件连接
func TestMailConnection(req component.BetterRequest[TestMailConnectionReq]) component.Response {
	if req.Params.TestEmail == "" {
		return component.FailResponseCode(component.MessageAdminTestEmailRequired, nil)
	}

	err := mailservice.SendTestEmailWithConfig(req.Params.Settings, req.Params.TestEmail)
	if err != nil {
		errText := err.Error()
		return component.SuccessResponse(TestMailConnectionResp{
			Success:     false,
			MessageCode: component.MessageAdminTestEmailFailed,
			Params:      component.MessageParams{"error": errText},
		})
	}

	return component.SuccessResponse(TestMailConnectionResp{
		Success:     true,
		MessageCode: component.MessageAdminTestEmailSuccess,
		Params:      component.MessageParams{"email": req.Params.TestEmail},
	})
}

// GetAnnouncement 获取公告设置
func GetAnnouncement(req component.BetterRequest[component.Null]) component.Response {
	config := hotdataserve.GetAnnouncementConfigCache()
	return component.SuccessResponse(config.Canonical())
}

type SaveAnnouncementReq struct {
	Settings *pageConfig.AnnouncementConfig `json:"settings" binding:"required"`
}

// SaveAnnouncement 保存公告设置
func SaveAnnouncement(req component.BetterRequest[SaveAnnouncementReq]) component.Response {
	config := req.Params.Settings.Canonical()
	seen := make(map[string]bool, len(config.Items))
	for _, item := range config.Items {
		if item.ID == "" || seen[item.ID] {
			return component.FailResponseCode(component.MessageRequestInvalidFormat, nil)
		}
		seen[item.ID] = true
	}
	_, _, err := pageConfig.EditConfig(pageConfig.Announcement, defaultconfig.GetDefaultAnnouncementConfig(), func(previous *pageConfig.AnnouncementConfig) bool {
		config.SetUpdateTime(*previous, time.Now())
		*previous = config
		return true
	})
	if err != nil {
		return configSaveResult(err)
	}
	return pageConfigSaved()
}

// GetSecuritySettings 获取安全与注册设置
func GetSecuritySettings(req component.BetterRequest[component.Null]) component.Response {
	res, err := hotdataserve.LoadSecuritySettings()
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	if res.RegistrationCaptcha != nil {
		res.RegistrationCaptcha.Secret = ""
	}
	return component.SuccessResponse(res)
}

type SaveSecuritySettingsReq struct {
	Settings pageConfig.SecurityAndRegistration `json:"settings" validate:"required"`
}

// SaveSecuritySettings 保存安全与注册设置
func SaveSecuritySettings(req component.BetterRequest[SaveSecuritySettingsReq]) component.Response {
	previous, err := pageConfig.SecuritySettingsForPolicy(defaultconfig.GetDefaultSecuritySettingsConfig())
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	if err := registrationservice.PrepareCaptchaSettings(&req.Params.Settings, previous.RegistrationCaptcha); err != nil {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	if err := registrationservice.ValidateSettings(&req.Params.Settings); err != nil {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	if err := adminpolicyservice.SaveSecuritySettings(req.Params.Settings); err != nil {
		if errors.Is(err, adminpolicyservice.ErrNoUsableAdministrator) {
			return component.FailResponseCode(component.MessageAdminRestrictionProtected, nil)
		}
		return configSaveResult(err)
	}
	return component.SuccessResponseCode("success", component.MessageOperationSuccess, nil)
}

type SaveSensitiveWordSettingsReq struct {
	ClearToken bool                           `json:"clearToken"`
	Settings   pageConfig.SensitiveWordConfig `json:"settings" validate:"required"`
}

func GetSensitiveWordSettings(req component.BetterRequest[component.Null]) component.Response {
	config, err := hotdataserve.SensitiveWordSettings()
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	hasToken := config.Token != ""
	config.Token = ""
	return component.SuccessResponse(component.DataMap{"settings": config, "hasToken": hasToken})
}

func SaveSensitiveWordSettings(req component.BetterRequest[SaveSensitiveWordSettingsReq]) component.Response {
	config := req.Params.Settings
	if err := contentmoderationservice.ValidateMode(config.Mode); err != nil {
		config.Mode = pageConfig.ModerationAfterReview
	}
	if config.Provider == "" {
		config.Provider = "local"
	}
	if config.Provider != "local" && config.Provider != "external" {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	if config.Provider == "external" {
		target, err := url.ParseRequestURI(config.URL)
		if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" || target.User != nil {
			return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
		}
	}
	_, _, err := pageConfig.EditConfig(pageConfig.SensitiveWordSettings, defaultconfig.GetDefaultSensitiveWordConfig(), func(previous *pageConfig.SensitiveWordConfig) bool {
		next := config
		if next.Token == "" && !req.Params.ClearToken && next.URL == previous.URL {
			next.Token = previous.Token
		}
		*previous = next
		return true
	})
	if err != nil {
		return configSaveResult(err)
	}
	return pageConfigSaved()
}

func SensitiveWordList(req component.BetterRequest[component.Null]) component.Response {
	return successDataMap("words", sensitiveWord.List(false))
}

type SensitiveWordSaveReq struct {
	Word sensitiveWord.Entity `json:"word" validate:"required"`
}

func SaveSensitiveWord(req component.BetterRequest[SensitiveWordSaveReq]) component.Response {
	word := req.Params.Word
	word.Word = strings.TrimSpace(word.Word)
	if word.Word == "" {
		return component.FailResponseCode("word_required", nil)
	}
	if word.Action == "" {
		word.Action = sensitiveWord.ActionReject
	}
	if len([]rune(word.Word)) > 128 || len([]rune(word.Replacement)) > 128 || (word.Action != sensitiveWord.ActionReject && word.Action != sensitiveWord.ActionReplace && word.Action != sensitiveWord.ActionRecord) {
		return component.FailResponseCode("invalid_sensitive_word", nil)
	}
	if err := sensitiveWord.Save(&word); err != nil {
		return component.FailResponseCode("word_save_failed", nil)
	}
	if err := sensitivewordservice.Refresh(); err != nil {
		return component.FailResponseError(err)
	}
	return successDataMap("word", word)
}

type SensitiveWordDeleteReq struct {
	Id uint64 `json:"id" validate:"required"`
}

func DeleteSensitiveWord(req component.BetterRequest[SensitiveWordDeleteReq]) component.Response {
	if err := sensitiveWord.Delete(req.Params.Id); err != nil {
		return component.FailResponseCode("word_delete_failed", nil)
	}
	if err := sensitivewordservice.Refresh(); err != nil {
		return component.FailResponseError(err)
	}
	return component.SuccessResponseCode("success", component.MessageOperationSuccess, nil)
}

// GetPostingSettings 获取发布内容设置
func GetPostingSettings(req component.BetterRequest[component.Null]) component.Response {
	res := hotdataserve.GetPostingSettingsConfigCache()
	limits := res.Onebox.EffectiveLimits()
	res.Onebox.Limits = &limits
	return component.SuccessResponse(res)
}

type SavePostingSettingsReq struct {
	Settings *struct {
		pageConfig.PostingContent
		Discussion *struct {
			AllowAuthorClose *bool `json:"allowAuthorClose"`
		} `json:"discussion"`
	} `json:"settings" binding:"required"`
}

// SavePostingSettings 保存发布内容设置
func SavePostingSettings(req component.BetterRequest[SavePostingSettingsReq]) component.Response {
	if err := attachmentservice.ValidateConfig(req.Params.Settings.Attachments); err != nil {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	domains, err := outbound.NormalizeDomains(req.Params.Settings.ExternalLinks.Whitelist)
	if err != nil {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	req.Params.Settings.ExternalLinks.Whitelist = domains
	domains, err = outbound.NormalizeDomains(req.Params.Settings.Onebox.Domains)
	if err != nil {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	req.Params.Settings.Onebox.Domains = domains
	box := &req.Params.Settings.Onebox
	if box.Limits == nil {
		limits := hotdataserve.GetOneboxLimits()
		box.Limits = &limits
	}
	box.BlockedDomains, err = outbound.NormalizeDomains(box.BlockedDomains)
	if err != nil || box.MaxPerPost < 0 || box.MaxPerPost > pageConfig.MaxOneboxPerPost || !box.Limits.Valid() {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	var allowAuthorClose *bool
	if req.Params.Settings.Discussion != nil {
		allowAuthorClose = req.Params.Settings.Discussion.AllowAuthorClose
	}
	if err := pageConfig.SavePostingConfig(req.Params.Settings.PostingContent, allowAuthorClose); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return pageConfigSaved()
}

func GetHttpNotifySettings(req component.BetterRequest[component.Null]) component.Response {
	return component.SuccessResponse(hotdataserve.GetHttpNotifyConfigCache())
}

type SaveHttpNotifySettingsReq struct {
	Settings *pageConfig.HttpNotifyConfig `json:"settings" binding:"required"`
}

func SaveHttpNotifySettings(req component.BetterRequest[SaveHttpNotifySettingsReq]) component.Response {
	config := *req.Params.Settings
	if err := httpnotifyservice.ValidateConfig(config); err != nil {
		slog.Warn("save HTTP notification settings rejected", "err", err)
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	return savePageConfig(pageConfig.HttpNotify, config)
}
