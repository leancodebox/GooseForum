package forum

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/markdown2html"
	"github.com/leancodebox/GooseForum/app/bundles/pageutil"
	"github.com/leancodebox/GooseForum/app/bundles/redirectopt"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/transform"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserAction"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/userActivities"
	"github.com/leancodebox/GooseForum/app/models/forum/userFollow"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/chatservice"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/mentionservice"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/notificationservice"
	"github.com/leancodebox/GooseForum/app/service/oauthservice"
	"github.com/leancodebox/GooseForum/app/service/oneboxservice"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/postservice"
	"github.com/leancodebox/GooseForum/app/service/searchservice"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
	"github.com/leancodebox/GooseForum/app/service/topicunseenservice"
	"github.com/leancodebox/GooseForum/app/service/unreadservice"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
	"github.com/leancodebox/GooseForum/app/service/userservice"
	"github.com/samber/lo"
)

func siteTitle() string {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	if siteConfig.SiteName != "" {
		return siteConfig.SiteName
	}
	return "GooseForum"
}

func pageTitle(title string) string {
	siteName := siteTitle()
	if title == "" || title == siteName {
		return siteName
	}
	return title + " - " + siteName
}

func buildLayout(c *gin.Context, activeKey string) page.LayoutPayload {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	chrome := hotdataserve.GetSiteChromeConfigCache()
	currentUser := component.GetLoginUser(c)
	viewer := page.ViewerPayload{}
	if currentUser != nil {
		viewer = page.ViewerPayload{
			TrustLevel:                currentUser.TrustLevel,
			ID:                        currentUser.UserId,
			Username:                  currentUser.Username,
			Nickname:                  currentUser.Nickname,
			Email:                     currentUser.Email,
			AvatarURL:                 currentUser.AvatarUrl,
			IsAuthenticated:           currentUser.UserId > 0,
			CanAccessAdmin:            currentUser.CanAccessAdmin,
			IsModerator:               false,
			RequiresEmailVerification: currentUser.UserId > 0 && currentUser.IsActivated == users.ActivationPending && (hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification || currentUser.RequiresEmailVerification),
			AdminPermissions:          buildAdminPermissions(currentUser.UserId),
		}
		if currentUser.UserId > 0 {
			if state, subscribed, err := users.ViewerState(currentUser.UserId, hotdataserve.GetMailSettingsConfigCache().InteractionsEnabled()); err == nil {
				viewer.InteractionMail = subscribed
				viewer.TrustLevel = int16(state.TrustLevel)
				viewer.RestrictionStatus = state.EffectiveRestriction(time.Now())
				viewer.RestrictionUntil = state.RestrictionUntil
				viewer.RestrictionReason = state.RestrictionReason
			}
		}
	}
	snapshot, accessOK := requestAccessSnapshot(c)
	if accessOK {
		viewer.IsModerator = snapshot.HasAnyManage()
	}
	unread := page.UnreadStatusPayload{}
	if accessOK {
		unread = buildUnreadStatus(viewer.ID, snapshot)
	}
	visibleCategories := []*category.Entity{}
	if accessOK {
		for _, item := range hotdataserve.GetCategory() {
			if item != nil && snapshot.CanReadCategory(item.Id) {
				visibleCategories = append(visibleCategories, item)
			}
		}
	}

	footerInfo := chrome.FooterInfo
	footerPrimary := make([]string, 0, len(footerInfo.Primary))
	for _, item := range footerInfo.Primary {
		footerPrimary = append(footerPrimary, item.Content)
	}
	brandType := chrome.BrandType
	brandText := chrome.BrandText
	brandImage := chrome.BrandImage

	favicon, touchIcon := siteConfig.SiteLogo, ""
	if icon := siteConfig.SiteIcon; icon != nil {
		if icon.Favicon != "" {
			favicon = icon.Favicon
		}
		touchIcon = icon.Touch
	}
	return page.LayoutPayload{
		Site: page.SitePayload{
			DefaultLocale:   i18n.Normalize(siteConfig.DefaultLocale),
			Name:            siteConfig.SiteName,
			Description:     siteConfig.SiteDescription,
			Logo:            siteConfig.SiteLogo,
			Favicon:         favicon,
			TouchIcon:       touchIcon,
			ExternalLinks:   siteConfig.ExternalLinks,
			ImageUploadMode: string(filestorage.ImageUploadMode()),
			BrandType:       brandType,
			BrandText:       brandText,
			BrandImage:      brandImage,
		},
		Viewer:  viewer,
		Header:  buildHeaderNavItems(chrome.Header),
		Sidebar: buildSidebarPayload(chrome, visibleCategories, activeKey),
		Footer: page.FooterPayload{
			Links:   footerInfo.List,
			Primary: footerPrimary,
		},
		Unread: unread,
		Theme:  buildThemePayload(c),
	}
}

func buildThemePayload(c *gin.Context) page.ThemePayload {
	runtimeTheme := themeservice.Runtime()
	colors := runtimeTheme.Colors.Payload()
	current := currentThemeFromCookie(c)
	return page.ThemePayload{
		Enabled:    runtimeTheme.Enabled,
		Href:       runtimeTheme.Href,
		Colors:     colors,
		Current:    current,
		ThemeColor: themeColor(colors, current),
	}
}

func currentThemeFromCookie(c *gin.Context) string {
	if c != nil {
		if value, err := c.Cookie("goose-site-theme"); err == nil && isSiteTheme(value) {
			return value
		}
	}
	return themeservice.LightName
}

func isSiteTheme(value string) bool {
	return value == themeservice.LightName || value == themeservice.DarkName
}

func themeColor(colors map[string]string, current string) string {
	if color := colors[current]; color != "" {
		return color
	}
	if color := colors[themeservice.LightName]; color != "" {
		return color
	}
	if current == themeservice.DarkName {
		return "#101010"
	}
	return "#fbfdff"
}

func buildAdminPermissions(userID uint64) []uint64 {
	roleID, ok := userservice.GetUserRoleId(userID)
	if !ok || roleID == 0 {
		return []uint64{}
	}
	items := permission.GetPermissionByRoleId(roleID)
	if slices.Contains(items, permission.Admin) {
		items = permission.All()
	}
	all := permission.All()
	items = lo.Filter(items, func(item permission.Enum, _ int) bool {
		return slices.Contains(all, item)
	})
	return lo.Map(items, func(item permission.Enum, _ int) uint64 {
		return item.Id()
	})
}

func buildUnreadStatus(userID uint64, snapshot accesscontrol.Snapshot) page.UnreadStatusPayload {
	status := unreadservice.GetStatusForAudience(userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
	return page.UnreadStatusPayload{
		Notifications:     status.Notifications,
		Messages:          status.Messages,
		ModerationReports: moderationservice.HasOpenReportsForScope(snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs()),
	}
}

func buildSidebarPayload(chrome pageConfig.SiteChromeConfig, categories []*category.Entity, activeKey string) page.SidebarPayload {
	categoryItems := make([]page.CategoryNavPayload, 0, len(categories))
	for _, category := range categories {
		if category == nil {
			continue
		}
		categoryItems = append(categoryItems, page.CategoryNavPayload{
			ID:    category.Id,
			Label: category.Name,
			URL:   categoryURL(category),
			Color: category.Color,
			Icon:  category.Icon,
		})
	}

	return page.SidebarPayload{
		Main:              buildChromeNavItems(chrome.MainMenu),
		Resources:         buildChromeNavItems(chrome.Resources),
		HiddenSystemLinks: chrome.HiddenSidebarSystemLinks,
		Groups:            buildChromeSidebarGroups(chrome.SidebarGroups),
		Categories:        categoryItems,
		ActiveKey:         activeKey,
	}
}

func buildChromeSidebarGroups(groups []pageConfig.ChromeGroup) []page.SidebarGroupPayload {
	result := make([]page.SidebarGroupPayload, 0, len(groups))
	for _, group := range groups {
		items := buildChromeNavItems(group.Items)
		if (group.Title == "" && group.I18nLabel == "") || len(items) == 0 {
			continue
		}
		result = append(result, page.SidebarGroupPayload{
			Key:       group.ID,
			Title:     group.Title,
			I18nLabel: group.I18nLabel,
			Items:     items,
		})
	}
	return result
}

func buildHeaderNavItems(items []pageConfig.ChromeItem) []page.NavItemPayload {
	defaults := defaultconfig.GetDefaultSiteChromeHeader()
	if len(items) == 0 {
		return buildChromeNavItems(defaults)
	}
	result := buildChromeNavItems(items)
	for i := range result {
		if result[i].I18nLabel != "" {
			continue
		}
		for _, item := range defaults {
			if result[i].Key == item.ID {
				result[i].I18nLabel = item.I18nLabel
				break
			}
		}
	}
	return result
}

func buildChromeNavItems(items []pageConfig.ChromeItem) []page.NavItemPayload {
	result := make([]page.NavItemPayload, 0, len(items))
	for _, item := range items {
		if !item.Enabled || (item.Label == "" && item.I18nLabel == "") {
			continue
		}
		url := item.URL
		if url == "" {
			url = "#"
		}
		result = append(result, page.NavItemPayload{
			Key:       item.ID,
			Label:     item.Label,
			I18nLabel: item.I18nLabel,
			URL:       url,
			Icon:      item.Icon,
		})
	}
	return result
}

func buildPagePagination(pageNum int, hasNext bool, nextURL func(int) string) page.PaginationPayload {
	nextPage := 0
	if hasNext {
		nextPage = pageNum + 1
	}
	nextURLValue := ""
	if nextPage > 0 {
		nextURLValue = nextURL(nextPage)
	}
	return page.PaginationPayload{
		Page:     pageNum,
		NextPage: nextPage,
		HasNext:  nextPage > 0,
		NextURL:  nextURLValue,
	}
}

func buildTopicListPagination(pageNum int, hasNext bool, nextURL func(int) string) page.PaginationPayload {
	return buildPagePagination(pageNum, hasNext && pageNum < maxTopicListPage, nextURL)
}

func buildHomeProps(userID uint64, pageNum int, sort string, topics []*vo.TopicsSimpleVo, hasNext bool) page.HomeProps {

	announcement := hotdataserve.GetAnnouncementConfigCache()
	announcementItems := make([]page.AnnouncementItemPayload, 0, len(announcement.Items))
	for _, item := range announcement.ActiveItems() {
		announcementItems = append(announcementItems, page.AnnouncementItemPayload{ID: item.ID, Title: item.Title, HTML: item.HTML})
	}
	announcementHTML := ""
	if len(announcementItems) > 0 {
		announcementHTML = announcementItems[0].HTML
	}
	return page.HomeProps{
		Sort:   sort,
		Tabs:   buildHomeTabs(sort),
		Topics: buildTrackedTopicPayloads(userID, topics),
		Pagination: buildTopicListPagination(pageNum, hasNext, func(nextPage int) string {
			return buildHomePageURL(sort, nextPage)
		}),
		Announcement: page.AnnouncementPayload{
			Enabled:     announcement.Enabled,
			HTML:        announcementHTML,
			PublishedAt: announcement.PublishedAt,
			Items:       announcementItems,
		},
	}
}

func buildTrackedTopicPayloads(userID uint64, topics []*vo.TopicsSimpleVo) []page.TopicPayload {
	payloads := buildTopicPayloads(topics)
	if userID == 0 || len(payloads) == 0 {
		return payloads
	}
	activities := make([]topicunseenservice.TopicActivity, 0, len(topics))
	for _, topic := range topics {
		if topic == nil || topic.Id == 0 {
			continue
		}
		activities = append(activities, topicunseenservice.TopicActivity{
			TopicID:      topic.Id,
			LastPostID:   topic.LastPostId,
			LastPostedAt: topic.LastPostedAt,
		})
	}
	unseen, err := topicunseenservice.Resolve(userID, activities, time.Now())
	if err != nil {
		slog.Warn("resolve topic unseen state failed", "userId", userID, "error", err)
		return payloads
	}
	for i := range payloads {
		payloads[i].Unseen = unseen[payloads[i].ID]
	}
	return payloads
}

func buildLoginPageProps(c *gin.Context) page.LoginPageProps {
	mode := loginInitialMode(c)
	redirectURL := redirectopt.Local(c.Query("redirect"))
	securityConfig := hotdataserve.GetSecuritySettingsConfigCache()
	invitationCode := strings.TrimSpace(c.Query("invitation"))
	if invitationCode == "" {
		invitationCode = strings.TrimSpace(c.Query("invitationCode"))
	}
	providers := oauthservice.EnabledProviders()
	if c.Query("force") == "true" {
		providers = nil
	}
	providerPayloads := make([]page.OAuthProviderPayload, 0, len(providers))
	for _, provider := range providers {
		loginURL := "/api/auth/" + url.PathEscape(provider.Key) + "?mode=login"
		if redirectURL != "" {
			loginURL += "&redirect=" + url.QueryEscape(redirectURL)
		}
		providerPayloads = append(providerPayloads, page.OAuthProviderPayload{
			Key: provider.Key, DisplayName: provider.DisplayName, LoginURL: loginURL,
		})
	}
	provider, siteKey := "image", ""
	if cfg := securityConfig.RegistrationCaptcha; cfg != nil {
		provider, siteKey = cfg.Provider, cfg.SiteKey
	}
	titles := make(map[string]page.AgreementTitles, len(i18n.SupportedLocales))
	for _, lang := range i18n.SupportedLocales {
		terms, _ := hotdataserve.RegistrationAgreement("terms", lang)
		privacy, _ := hotdataserve.RegistrationAgreement("privacy", lang)
		titles[lang] = page.AgreementTitles{Terms: terms.Title, Privacy: privacy.Title}
	}
	return page.LoginPageProps{AgreementTitles: titles,
		RegistrationCaptcha: provider, CaptchaSiteKey: siteKey,
		InitialMode: mode, RedirectURL: redirectURL, OAuthProviders: providerPayloads,
		InviteOnly: securityConfig.InviteOnly, InvitationCode: invitationCode,
	}
}

func loginInitialMode(c *gin.Context) string {
	mode := c.Query("mode")
	if mode == "forgot" || c.Query("forgot") == "true" || c.Query("model") == "forgot" {
		return "forgot"
	}
	if mode == "register" || c.Query("register") == "true" || c.Query("model") == "register" {
		return "register"
	}
	return "login"
}

func buildHomeTabs(sort string) []page.TabPayload {
	return []page.TabPayload{
		{Key: "latest", URL: "/", Active: sort == "latest" || sort == ""},
		{Key: "hot", URL: "/?sort=hot", Active: sort == "hot"},
		{Key: "popular", URL: "/?sort=popular", Active: sort == "popular"},
	}
}

func buildTopicPayloads(topics []*vo.TopicsSimpleVo) []page.TopicPayload {
	categoryMap := hotdataserve.CategoryMap()
	res := make([]page.TopicPayload, 0, len(topics))
	for _, topic := range topics {
		if topic == nil {
			continue
		}
		categories := make([]page.TopicCategoryPayload, 0, len(topic.CategoriesId))
		for i, categoryID := range topic.CategoriesId {
			if category := categoryMap[categoryID]; category != nil {
				if category.Name != "" {
					categories = append(categories, buildTopicCategoryPayload(category))
				}
				continue
			}
			if i < len(topic.Categories) && topic.Categories[i] != "" {
				name := topic.Categories[i]
				categories = append(categories, page.TopicCategoryPayload{
					ID:    categoryID,
					Name:  name,
					URL:   urlconfig.Category(name, categoryID),
					Color: "#9ca3af",
				})
			}
		}

		res = append(res, page.TopicPayload{
			ID:               topic.Id,
			Title:            topic.Title,
			Description:      topic.Description,
			FirstImageURL:    topic.FirstImageURL,
			URL:              urlconfig.PostDetail(topic.Id),
			PinWeight:        topic.PinWeight,
			ProcessStatus:    topic.ProcessStatus,
			IsQuestion:       topic.IsQuestion,
			Solved:           topic.Solved,
			DiscussionClosed: topic.DiscussionClosed,
			Author: page.TopicAuthorPayload{
				ID:        topic.AuthorId,
				Username:  topic.Username,
				Nickname:  topic.Nickname,
				AvatarURL: topic.AvatarUrl,
				WornBadge: topic.WornBadge,
			},
			Participants:   buildParticipants(topic),
			Categories:     categories,
			ReplyCount:     topic.CommentCount,
			ViewCount:      topic.ViewCount,
			ActivityText:   topic.LastUpdateTime,
			LastUpdateTime: topic.LastUpdateTime,
		})
	}
	return res
}

func buildParticipants(topic *vo.TopicsSimpleVo) []page.TopicAuthorPayload {
	const limit = 4
	var unique [limit]page.TopicAuthorPayload
	participants := unique[:0]
	add := func(user page.TopicAuthorPayload) {
		if user.ID == 0 {
			return
		}
		for i := range participants {
			if participants[i].ID == user.ID {
				return
			}
		}
		participants = append(participants, user)
	}
	for _, poster := range topic.Posters {
		add(page.TopicAuthorPayload{ID: poster.Id, Username: poster.Username, Nickname: poster.Nickname, AvatarURL: poster.AvatarUrl, WornBadge: poster.WornBadge})
		if len(participants) == limit {
			return slices.Clone(participants)
		}
	}
	add(page.TopicAuthorPayload{ID: topic.AuthorId, Username: topic.Username, Nickname: topic.Nickname, AvatarURL: topic.AvatarUrl, WornBadge: topic.WornBadge})
	return slices.Clone(participants)
}

func buildHomePageURL(sort string, pageNum int) string {
	if pageNum <= 0 {
		return ""
	}
	if pageNum == 1 {
		if sort != "" && sort != "latest" {
			values := url.Values{}
			values.Set("sort", sort)
			return "/?" + values.Encode()
		}
		return "/"
	}
	values := url.Values{}
	if sort != "" && sort != "latest" {
		values.Set("sort", sort)
	}
	values.Set("page", strconv.Itoa(pageNum))
	return "/?" + values.Encode()
}

func categoryURL(category *category.Entity) string {
	slug := category.Slug
	if slug == "" {
		slug = category.Name
	}
	return urlconfig.Category(slug, category.Id)
}

func activeKeyForHome(sort string) string {
	switch sort {
	case "hot":
		return "hot"
	case "popular":
		return "popular"
	default:
		return "topics"
	}
}

func buildPageURL(c *gin.Context) string {
	return component.GetBaseUri(c) + c.Request.URL.String()
}

func buildHomeMeta(c *gin.Context, pageNum int, sort string, hasNext bool) page.Meta {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	canonicalPath := "/"
	if sort == "latest" && pageNum > 1 {
		canonicalPath = buildHomePageURL(sort, pageNum)
	}
	meta := page.Meta{
		Title:       siteTitle(),
		Description: siteConfig.SiteDescription,
		Canonical:   component.GetBaseUri(c) + canonicalPath,
	}
	if pageNum > 1 {
		meta.PrevURL = buildHomePageURL(sort, pageNum-1)
	}
	if hasNext {
		meta.NextURL = buildHomePageURL(sort, pageNum+1)
	}
	return meta
}

func buildTopicDetailProps(c *gin.Context, topic *topics.Entity, window topicWindow) page.TopicDetailProps {
	currentUserID := component.LoginUserId(c)
	postEntities := window.items
	var anchorID uint64
	if window.anchorPostNo > 1 {
		for _, post := range postEntities {
			anchorID = post.Id
			if post.PostNo >= window.anchorPostNo {
				break
			}
		}
	}
	relations := loadPostRelations(postEntities, topic.UserId)
	snapshot := cachedAccessSnapshot(c)
	canModerate := snapshot.CanManageAnyCategory(topic.CategoryIds)
	account := component.AuthenticatedAccount(c, currentUserID)
	discussion, canPost := topicservice.DiscussionCapabilities(account, topic, snapshot)

	detail := buildTopicDetailPayload(c, topic, window.first, relations)
	discussion.CanManageAnswers = discussion.CanManageAnswers && detail.IsQuestion
	var answers []solutions.VisibleAnswer
	if detail.IsQuestion {
		var err error
		answers, err = solutions.Visible(topic.Id)
		if err != nil {
			slog.Error("read topic answers", "topic", topic.Id, "error", err)
		}
		for i := range answers {
			answers[i].Excerpt = markdown2html.ExtractPreviewVersion(answers[i].Content, 200, answers[i].SourceVersion)
		}
	}
	return page.TopicDetailProps{
		Answers: answers,
		Topic:   detail,
		PostStream: buildPostWindowPayloadFromEntities(
			topic,
			postEntities,
			relations,
			currentUserID,
			canModerate,
			window.hasBefore,
			window.hasAfter,
			int64(topic.PostSeq),
			topic.PostSeq,
			anchorID,
		),
		HotTopics: buildTopicHotTopics(c, topic.Id),
		Permissions: page.TopicPermissions{
			DiscussionPermissions: discussion,
			IsOwnTopic:            currentUserID == topic.UserId,
			CanPost:               canPost,
			CanModerateTopic:      canModerate,
		},
	}
}

func buildPostWindowPayloadFromEntities(topic *topics.Entity, postEntities []*posts.Entity, relations postRelations, currentUserID uint64, canModerate bool, hasBefore bool, hasAfter bool, total int64, maxPostNo uint64, anchorPostID uint64) page.PostWindowPayload {
	payloadPosts, replyTargets := buildPostPayloads(topic, postEntities, relations, currentUserID, canModerate)
	var beforePostNo uint64
	var afterPostNo uint64
	if len(postEntities) > 0 {
		beforePostNo = postEntities[0].PostNo
		afterPostNo = postEntities[len(postEntities)-1].PostNo
	}
	return page.PostWindowPayload{
		Posts:        payloadPosts,
		ReplyTargets: replyTargets,
		AnchorPostID: anchorPostID,
		BeforePostNo: beforePostNo,
		AfterPostNo:  afterPostNo,
		HasBefore:    hasBefore,
		HasAfter:     hasAfter,
		Total:        total,
		MaxPostNo:    maxPostNo,
	}
}

type postRelations struct {
	posts        map[uint64]*posts.Entity
	authors      map[uint64]*users.TopicAuthor
	badges       map[uint64]*badgeservice.UserBadge
	participants []uint64
}

func (r postRelations) author(id uint64) page.TopicAuthorPayload {
	return userPayloadWithWornBadge(id, r.authors, r.badges[id])
}

// Fetch reply targets before authors so that users and badges need only one batch.
// Authors of off-window replies must not appear in the participant list.
func loadPostRelations(items []*posts.Entity, topicAuthorID uint64) postRelations {
	r := postRelations{posts: make(map[uint64]*posts.Entity, len(items))}
	ids := make([]uint64, 0, len(items)+1)
	seen := make(map[uint64]bool, len(items)+1)
	add := func(id uint64) {
		if id != 0 && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	add(topicAuthorID)
	for _, post := range items {
		if post != nil {
			r.posts[post.Id] = post
			add(post.UserId)
		}
	}
	r.participants = ids
	var missing []uint64
	for _, post := range items {
		if post == nil || post.ReplyToPostId == 0 {
			continue
		}
		if _, ok := r.posts[post.ReplyToPostId]; !ok {
			r.posts[post.ReplyToPostId] = nil
			missing = append(missing, post.ReplyToPostId)
		}
	}
	for _, parent := range posts.GetByIds(missing) {
		if parent != nil {
			r.posts[parent.Id] = parent
			add(parent.UserId)
		}
	}
	r.authors = transform.TopicAuthorMap(ids)
	r.badges = badgeservice.GetWornBadges(transform.SelectedWornBadgeCodes(r.authors))
	return r
}

func buildPostPayloads(topic *topics.Entity, postEntities []*posts.Entity, relations postRelations, currentUserID uint64, canModerate bool) ([]page.PostPayload, []page.ReplyTargetPayload) {
	render := oneboxservice.Renderer(topic, postEntities, currentUserID)
	postMap := relations.posts
	res := make([]page.PostPayload, 0, len(postEntities))
	replyTargets := make([]page.ReplyTargetPayload, 0)
	seenReplyTargets := make(map[uint64]struct{})
	for _, item := range postEntities {
		if item == nil {
			continue
		}
		author := relations.author(item.UserId)
		postservice.EnsureRenderedHTML(item)
		replyToName, replyToUserID := "", uint64(0)
		if item.ReplyToPostId > 0 {
			if parent, ok := postMap[item.ReplyToPostId]; ok && parent != nil && parent.TopicId == item.TopicId && (parent.ProcessStatus == 0 || canModerate) {
				parentAuthor := relations.author(parent.UserId)
				replyToName = parentAuthor.Username
				replyToUserID = parentAuthor.ID
			}
			if _, seen := seenReplyTargets[item.ReplyToPostId]; !seen {
				seenReplyTargets[item.ReplyToPostId] = struct{}{}
				replyTargets = append(replyTargets, buildReplyTargetPayload(item.TopicId, item.ReplyToPostId, postMap, relations.authors, relations.badges, canModerate))
			}
		}
		files := item.Attachments
		content := item.Content
		renderedContent := render(item)
		isHidden := item.ProcessStatus != 0
		if isHidden && !canModerate {
			files = nil
			content = ""
			renderedContent = ""
		}
		res = append(res, page.PostPayload{
			SourceVersion: item.SourceVersion,
			Attachments:   files, Version: item.ModerationVersion,
			ID:              item.Id,
			TopicID:         item.TopicId,
			PostNo:          item.PostNo,
			Content:         content,
			RenderedContent: renderedContent,
			ProcessStatus:   item.ProcessStatus,
			IsHidden:        isHidden,
			CanModerate:     canModerate,
			Author:          author,
			CreatedAt:       item.CreatedAt.Format(time.DateTime),
			ReplyToPostID:   item.ReplyToPostId,
			ReplyToUserID:   replyToUserID,
			ReplyToUsername: replyToName,
			IsOwnPost:       currentUserID == item.UserId,
			UpdatedAt:       item.UpdatedAt.Format(time.DateTime),
		})
	}
	values := make([]string, 0, len(res)+len(replyTargets))
	for _, post := range res {
		values = append(values, post.RenderedContent)
	}
	for _, target := range replyTargets {
		values = append(values, target.RenderedContent)
	}
	hydrated := mentionservice.HydrateHTMLs(values)
	for i := range res {
		res[i].RenderedContent = hydrated[i]
	}
	for i := range replyTargets {
		replyTargets[i].RenderedContent = hydrated[len(res)+i]
	}
	return res, replyTargets
}

func buildReplyTargetPayload(topicID, postID uint64, postMap map[uint64]*posts.Entity, userMap map[uint64]*users.TopicAuthor, wornBadges map[uint64]*badgeservice.UserBadge, canModerate bool) page.ReplyTargetPayload {
	target := page.ReplyTargetPayload{ID: postID, Unavailable: true}
	parent, ok := postMap[postID]
	if !ok || parent == nil || parent.TopicId != topicID {
		return target
	}
	if parent.ProcessStatus != 0 && !canModerate {
		return target
	}
	target.PostNo = parent.PostNo
	target.Author = userPayloadWithWornBadge(parent.UserId, userMap, wornBadges[parent.UserId])
	target.RenderedContent = postservice.EnsureRenderedHTML(parent)
	target.Unavailable = false
	return target
}

func loadTopicList(c *gin.Context, snapshot accesscontrol.Snapshot, categoryID uint64, sort string, page int, filter string) (hotdataserve.TopicSimpleVoPage, error) {
	q := hotdataserve.TopicListQuery{
		CategoryID: categoryID, Sort: sort, Page: page, Filter: filter,
		Readable: snapshot.ReadableCategoryIDs(), Global: snapshot.HasGlobalManage(),
	}
	if audience, ok := snapshot.ListCacheAudience(); ok {
		q.Audience = audience
	}
	return q.Get(c.Request.Context())
}

func buildTopicHotTopics(c *gin.Context, currentTopicID uint64) []page.TopicPayload {
	snapshot := cachedAccessSnapshot(c)
	topicPage, err := loadTopicList(c, snapshot, 0, "hot", 1, "all")
	if err != nil {
		slog.Error("load topic list", "err", err)
		return nil
	}
	filtered := make([]*vo.TopicsSimpleVo, 0, 6)
	for _, topic := range topicPage.Topics {
		if topic == nil || topic.Id == currentTopicID {
			continue
		}
		filtered = append(filtered, topic)
		if len(filtered) >= 6 {
			break
		}
	}
	return buildTopicPayloads(filtered)
}

func buildTopicDetailPayload(c *gin.Context, topic *topics.Entity, firstPost *posts.Entity, relations postRelations) page.TopicDetailPayload {
	participants := make([]page.TopicAuthorPayload, 0, min(12, len(relations.participants)))
	for _, id := range relations.participants {
		if id != topic.UserId && relations.authors[id] == nil {
			continue
		}
		participants = append(participants, relations.author(id))
		if len(participants) == 12 {
			break
		}
	}

	currentUserID := component.LoginUserId(c)
	isLiked := false
	isBookmarked := false
	isWatched := false
	if currentUserID > 0 {
		state := topicUserAction.GetByTopicId(currentUserID, topic.Id)
		isLiked = state.LikedAt != nil
		isBookmarked = state.BookmarkedAt != nil
		isWatched = state.WatchedAt != nil
	}

	createdAt := topic.CreatedAt
	updatedAt := topic.UpdatedAt
	if firstPost != nil {
		createdAt = firstPost.CreatedAt
		updatedAt = firstPost.UpdatedAt
	}
	lastPostedAt := createdAt
	if topic.LastPostedAt != nil && !topic.LastPostedAt.IsZero() {
		lastPostedAt = *topic.LastPostedAt
	}

	categoryMap := hotdataserve.CategoryMap()
	return page.TopicDetailPayload{
		IsQuestion:               categoryMap[topic.MainCategoryId].IsQuestion(),
		ID:                       topic.Id,
		Title:                    topic.Title,
		Description:              topic.Excerpt,
		FirstImageURL:            topic.FirstImageURL,
		URL:                      urlconfig.PostDetail(topic.Id),
		TopicStatus:              topic.Status,
		ProcessStatus:            topic.ProcessStatus,
		DiscussionClosed:         topic.DiscussionState != topics.DiscussionOpen,
		DiscussionClosedByAuthor: topic.DiscussionState == topics.DiscussionClosedByAuthor,
		Author:                   relations.author(topic.UserId),
		Participants:             participants,
		Categories:               categoryPayloads(topic.CategoryIds, categoryMap),
		ReplyCount:               topic.ReplyCount,
		MaxPostNo:                topic.PostSeq,
		ViewCount:                topic.ViewCount,
		LikeCount:                topic.LikeCount,
		IsLiked:                  isLiked,
		IsBookmarked:             isBookmarked,
		IsWatched:                isWatched,
		CreatedAt:                createdAt.Format(time.DateTime),
		UpdatedAt:                updatedAt.Format(time.DateTime),
		LastPostedAt:             lastPostedAt.Format(time.DateTime),
	}
}

func categoryPayloads(ids []uint64, categoryMap map[uint64]*category.Entity) []page.TopicCategoryPayload {
	res := make([]page.TopicCategoryPayload, 0, len(ids))
	for _, id := range ids {
		if category := categoryMap[id]; category != nil {
			res = append(res, buildTopicCategoryPayload(category))
		}
	}
	return res
}

func buildTopicCategoryPayload(category *category.Entity) page.TopicCategoryPayload {
	return page.TopicCategoryPayload{
		ID:    category.Id,
		Name:  category.Name,
		URL:   categoryURL(category),
		Color: category.Color,
		Icon:  category.Icon,
	}
}

func userPayload(userID uint64, userMap map[uint64]*users.EntityComplete) page.TopicAuthorPayload {
	user, ok := userMap[userID]
	if !ok || user == nil {
		return page.TopicAuthorPayload{ID: userID, Username: "匿名用户", AvatarURL: urlconfig.GetDefaultAvatar()}
	}
	return page.TopicAuthorPayload{ID: userID, Username: user.Username, Nickname: user.Nickname, AvatarURL: user.GetWebAvatarUrl(), WornBadge: badgeservice.GetWornBadge(userID, user.WornBadgeCode)}
}

func userPayloadWithWornBadge(userID uint64, userMap map[uint64]*users.TopicAuthor, wornBadge *badgeservice.UserBadge) page.TopicAuthorPayload {
	user, ok := userMap[userID]
	if !ok || user == nil {
		return page.TopicAuthorPayload{ID: userID, Username: "匿名用户", AvatarURL: urlconfig.GetDefaultAvatar()}
	}
	return page.TopicAuthorPayload{ID: userID, Username: user.Username, Nickname: user.Nickname, AvatarURL: user.GetWebAvatarUrl(), WornBadge: wornBadge}
}

func buildTopicMeta(c *gin.Context, topic page.TopicDetailPayload, postStream ...[]page.PostPayload) page.Meta {
	baseURL := component.GetBaseUri(c)
	canonical := baseURL + topic.URL
	description := topic.Description
	if description == "" {
		description = i18n.T(requestLang(c), "meta.topicDesc", "title", topic.Title, "site", siteTitle())
	}
	inlineImages := topicImageURLs(topic, baseURL)
	shareImage := firstString(inlineImages)
	if shareImage == "" {
		shareImage = absolutePublicURL(hotdataserve.GetSiteSettingsConfigCache().SiteLogo, baseURL)
	}
	categoryNames := lo.Map(topic.Categories, func(item page.TopicCategoryPayload, _ int) string { return item.Name })
	section := ""
	if len(categoryNames) > 0 {
		section = categoryNames[0]
	}
	publishedAt := parsePayloadTime(topic.CreatedAt)
	modifiedAt := parsePayloadTime(topic.UpdatedAt)
	publishedTime := ""
	modifiedTime := ""
	if !publishedAt.IsZero() {
		publishedTime = publishedAt.Format(time.RFC3339)
	}
	if !modifiedAt.IsZero() {
		modifiedTime = modifiedAt.Format(time.RFC3339)
	}
	jsonLD := vo.ArticleJSONLD{
		Context:          "https://schema.org",
		Type:             "DiscussionForumPosting",
		Headline:         topic.Title,
		Description:      description,
		Text:             topicPlainText(requestLang(c), topic),
		Image:            inlineImages,
		Author:           vo.Person{Type: "Person", Name: topic.Author.DisplayName(), URL: baseURL + "/u/" + strconv.FormatUint(topic.Author.ID, 10)},
		Publisher:        vo.Organization{Type: "Organization", Name: siteTitle(), URL: baseURL},
		DatePublished:    publishedTime,
		DateModified:     modifiedTime,
		URL:              canonical,
		MainEntityOfPage: canonical,
		ArticleSection:   section,
		Keywords:         categoryNames,
		CommentCount:     topic.ReplyCount,
		InteractionStatistic: []vo.InteractionCounter{
			{Type: "InteractionCounter", InteractionType: "https://schema.org/CommentAction", UserInteractionCount: topic.ReplyCount},
			{Type: "InteractionCounter", InteractionType: "https://schema.org/LikeAction", UserInteractionCount: topic.LikeCount},
			{Type: "InteractionCounter", InteractionType: "https://schema.org/ViewAction", UserInteractionCount: topic.ViewCount},
		},
	}
	if len(postStream) > 0 {
		jsonLD.Comment = buildTopicJSONLDComments(postStream[0], canonical)
	}
	return page.Meta{
		Title:       pageTitle(topic.Title),
		Description: description,
		Canonical:   canonical,
		OpenGraph: &page.OpenGraphMeta{
			Title:         topic.Title,
			Description:   description,
			Type:          "article",
			URL:           canonical,
			SiteName:      siteTitle(),
			PublishedTime: publishedTime,
			ModifiedTime:  modifiedTime,
			Author:        topic.Author.Username,
			Section:       section,
			Tags:          categoryNames,
			Image:         shareImage,
		},
		Twitter: &page.TwitterMeta{
			Card:        "summary",
			Title:       topic.Title,
			Description: description,
			Image:       shareImage,
		},
		JSONLD: jsonLD,
	}
}

func setReplyShareMeta(meta *page.Meta, lang, topicTitle string, postNo uint64, stream []page.PostPayload) {
	for _, post := range stream {
		if post.PostNo != postNo || post.IsHidden || post.ProcessStatus != 0 {
			continue
		}
		title := i18n.T(lang, "meta.replyTitle", "author", post.Author.DisplayName(), "title", topicTitle)
		description := markdown2html.ExtractDescriptionVersion(post.Content, 200, post.SourceVersion)
		meta.OpenGraph.Title = title
		meta.OpenGraph.Description = description
		meta.OpenGraph.URL = fmt.Sprintf("%s/%d", strings.TrimRight(meta.Canonical, "/"), postNo)
		meta.OpenGraph.Author = post.Author.DisplayName()
		meta.OpenGraph.PublishedTime = ""
		meta.OpenGraph.ModifiedTime = ""
		meta.Twitter.Title = title
		meta.Twitter.Description = description
		return
	}
}

const (
	topicJSONLDCommentLimit     = 5
	topicJSONLDCommentTextLimit = 300
)

func buildTopicJSONLDComments(posts []page.PostPayload, canonical string) []vo.Comment {
	comments := make([]vo.Comment, 0, min(len(posts), topicJSONLDCommentLimit))
	for _, post := range posts {
		if post.PostNo <= 1 || post.IsHidden || post.ProcessStatus != 0 {
			continue
		}
		text := truncateSEOText(post.Content, topicJSONLDCommentTextLimit)
		if text == "" {
			continue
		}
		publishedAt := parsePayloadTime(post.CreatedAt)
		publishedTime := ""
		if !publishedAt.IsZero() {
			publishedTime = publishedAt.Format(time.RFC3339)
		}
		comments = append(comments, vo.Comment{
			Type:          "Comment",
			Text:          text,
			Author:        vo.Person{Type: "Person", Name: post.Author.Username},
			DatePublished: publishedTime,
			URL:           fmt.Sprintf("%s/%d", strings.TrimRight(canonical, "/"), post.PostNo),
		})
		if len(comments) >= topicJSONLDCommentLimit {
			break
		}
	}
	return comments
}

func topicPlainText(lang string, topic page.TopicDetailPayload) string {
	text := truncateSEOText(topic.Description, 1000)
	if text != "" {
		return text
	}
	if topic.Title != "" {
		return i18n.T(lang, "meta.topicDesc", "title", topic.Title, "site", siteTitle())
	}
	return i18n.T(lang, "meta.communityDesc", "site", siteTitle())
}

func topicImageURLs(topic page.TopicDetailPayload, baseURL string) []string {
	if imageURL := absolutePublicURL(topic.FirstImageURL, baseURL); imageURL != "" {
		return []string{imageURL}
	}
	return nil
}

func absolutePublicURL(value string, baseURL string) string {
	if value == "" || strings.HasPrefix(value, "data:") || strings.HasPrefix(value, "blob:") {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	if parsed.IsAbs() {
		if parsed.Scheme == "http" || parsed.Scheme == "https" {
			return parsed.String()
		}
		return ""
	}
	base, err := url.Parse(strings.TrimRight(baseURL, "/") + "/")
	if err != nil {
		return ""
	}
	return base.ResolveReference(parsed).String()
}

func firstString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func truncateSEOText(value string, limit int) string {
	value = strings.TrimSpace(value)
	for i := range value {
		if limit == 0 {
			return value[:i]
		}
		limit--
	}
	return value
}

func parsePayloadTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.ParseInLocation(time.DateTime, value, time.Local)
	if err == nil {
		return parsed
	}
	parsed, err = time.Parse(time.RFC3339, value)
	if err == nil {
		return parsed
	}
	return time.Time{}
}

const (
	userProfileTopicPageSize    = 20
	userProfileTimelinePageSize = 20
	userProfileConnectionLimit  = 24
)

func buildUserProfileProps(c *gin.Context, snapshot accesscontrol.Snapshot, user users.EntityComplete, section string, activityTab string) page.UserProfileProps {
	currentUserID := component.LoginUserId(c)
	showActivity := currentUserID == user.Id || !user.HideActivity
	showTopics := currentUserID == user.Id || !user.HideTopics
	showFollowing := currentUserID == user.Id || !user.HideFollowing
	excludedActions := []userActivities.ActionType{}
	if !showTopics {
		excludedActions = append(excludedActions, userActivities.ActionPost)
	}
	if !showFollowing {
		excludedActions = append(excludedActions, userActivities.ActionFollow)
	}
	isFollowing := userFollow.IsFollowing(currentUserID, user.Id)
	userCard, ok := userservice.GetUserCard(user.Id)
	if !ok {
		userCard = &vo.UserCard{}
	}
	userBadges := userCard.Badges
	card := *userCard
	userCard = &card
	userCard.Badges = nil
	userCard.IsFollowing = isFollowing
	userCard.IsSelf = currentUserID == user.Id

	badges := []badgeservice.UserBadge{}
	topicPayloads := []page.TopicPayload{}
	activities := []page.UserActivityPayload{}
	likes := []page.UserLikePayload{}
	following := []page.UserConnectionPayload{}
	followers := []page.UserConnectionPayload{}
	pagination := page.PaginationPayload{Page: 1}

	switch section {
	case userProfileSectionActivity:
		switch activityTab {
		case userProfileActivityTopics:
			if !showTopics {
				break
			}
			cursor := pageutil.ParseUintCursor(c.Query("cursor"))
			topicPage, _ := topics.GetPublishedByUserBeforeIdForAudience(user.Id, cursor, userProfileTopicPageSize+1, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
			topicPage, hasNext := pageutil.TrimPage(topicPage, userProfileTopicPageSize)
			topicPayloads = buildTopicPayloads(transform.Topics2Vo(topicPage, hotdataserve.CategoryMap()))
			pagination = buildUserActivityTopicPagination(user.Id, topicPage, hasNext)
		case userProfileActivityLikes:
			if !showActivity {
				break
			}
			refs, nextCursor := topicUserAction.ListLikedTopicRefsBeforeForAudience(user.Id, c.Query("cursor"), userProfileTimelinePageSize, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
			likes = buildUserLikes(refs)
			pagination = buildUserActivityLikePagination(user.Id, nextCursor)
		case userProfileActivityFollowing:
			if !showFollowing {
				break
			}
			following = buildUserConnections(userFollow.GetFollowingList(user.Id, 1, userProfileConnectionLimit))
		case userProfileActivityFollowers:
			if !showFollowing {
				break
			}
			followers = buildUserConnections(userFollow.GetFollowerList(user.Id, 1, userProfileConnectionLimit))
		default:
			if !showActivity {
				break
			}
			cursor := pageutil.ParseUintCursor(c.Query("cursor"))
			timeline, _ := userActivities.GetUserTimelineForAudience(user.Id, cursor, userProfileTimelinePageSize+1, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage(), excludedActions...)
			timeline, hasNext := pageutil.TrimPage(timeline, userProfileTimelinePageSize)
			activities = buildUserActivities(timeline)
			pagination = buildUserActivityTimelinePagination(user.Id, timeline, hasNext)
		}
	case userProfileSectionBadges:
		badges = userBadges
	default:
		badges = userBadges
		if showTopics {
			latestTopics, _ := topics.GetLatestPublishedByUserIdForAudience(user.Id, 8, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
			topicPayloads = buildTopicPayloads(transform.Topics2Vo(latestTopics, hotdataserve.CategoryMap()))
		}
		if showActivity {
			timeline, _ := userActivities.GetUserTimelineForAudience(user.Id, 0, 5, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage(), excludedActions...)
			activities = buildUserActivities(timeline)
		}
	}

	return page.UserProfileProps{
		User:         userCard,
		Section:      section,
		ActivityTab:  activityTab,
		Tabs:         buildUserProfileTabs(user.Id, section),
		ActivityTabs: buildUserProfileActivityTabs(user.Id, section, activityTab),
		Pagination:   pagination,
		Badges:       badges,
		Topics:       topicPayloads,
		Activities:   activities,
		Likes:        likes,
		Following:    following,
		Followers:    followers,
		IsOwnProfile: currentUserID == user.Id,
		CanMessage:   currentUserID > 0 && currentUserID != user.Id,
		CanFollow:    currentUserID > 0 && currentUserID != user.Id,
		MessageURL:   "/messages?userId=" + strconv.FormatUint(user.Id, 10) + "&username=" + url.QueryEscape(userCard.Nickname) + "&avatar=" + url.QueryEscape(userCard.AvatarUrl),
		SettingsURL:  "/settings",
	}
}

func buildUserActivityCursorPagination[T any](items []T, hasNext bool, id func(T) uint64, nextURL func(uint64) string) page.PaginationPayload {
	nextCursor := uint64(0)
	if hasNext && len(items) > 0 {
		nextCursor = id(items[len(items)-1])
	}
	return page.PaginationPayload{
		Page:     1,
		NextPage: 0,
		HasNext:  nextCursor > 0,
		NextURL:  nextURL(nextCursor),
	}
}

func buildUserActivityTopicPagination(userID uint64, topicItems []*topics.Entity, hasNext bool) page.PaginationPayload {
	return buildUserActivityCursorPagination(topicItems, hasNext, func(topic *topics.Entity) uint64 {
		return topic.Id
	}, func(cursor uint64) string {
		return buildUserActivityTopicCursorURL(userID, cursor)
	})
}

func buildUserActivityLikePagination(userID uint64, nextCursor string) page.PaginationPayload {
	return page.PaginationPayload{
		Page:     1,
		NextPage: 0,
		HasNext:  nextCursor != "",
		NextURL:  buildUserActivityLikeCursorURL(userID, nextCursor),
	}
}

func buildUserActivityTimelinePagination(userID uint64, activities []*userActivities.Entity, hasNext bool) page.PaginationPayload {
	return buildUserActivityCursorPagination(activities, hasNext, func(activity *userActivities.Entity) uint64 {
		return activity.Id
	}, func(cursor uint64) string {
		return buildUserActivityTimelineCursorURL(userID, cursor)
	})
}

func buildUserActivityTopicCursorURL(userID uint64, cursor uint64) string {
	if cursor == 0 {
		return ""
	}
	return fmt.Sprintf("/u/%d/%s/%s?cursor=%d", userID, userProfileSectionActivity, userProfileActivityTopics, cursor)
}

func buildUserActivityLikeCursorURL(userID uint64, cursor string) string {
	if cursor == "" {
		return ""
	}
	return fmt.Sprintf("/u/%d/%s/%s?cursor=%s", userID, userProfileSectionActivity, userProfileActivityLikes, url.QueryEscape(cursor))
}

func buildUserActivityTimelineCursorURL(userID uint64, cursor uint64) string {
	if cursor == 0 {
		return ""
	}
	return fmt.Sprintf("/u/%d/%s?cursor=%d", userID, userProfileSectionActivity, cursor)
}

func buildUserProfileTabs(userID uint64, active string) []page.TabPayload {
	baseURL := "/u/" + strconv.FormatUint(userID, 10)
	return []page.TabPayload{
		{Key: userProfileSectionSummary, URL: baseURL, Active: active == userProfileSectionSummary},
		{Key: userProfileSectionActivity, URL: baseURL + "/" + userProfileSectionActivity, Active: active == userProfileSectionActivity},
		{Key: userProfileSectionBadges, URL: baseURL + "/" + userProfileSectionBadges, Active: active == userProfileSectionBadges},
	}
}

func buildUserProfileActivityTabs(userID uint64, section string, active string) []page.TabPayload {
	if section != userProfileSectionActivity {
		return nil
	}
	baseURL := "/u/" + strconv.FormatUint(userID, 10) + "/" + userProfileSectionActivity
	return []page.TabPayload{
		{Key: userProfileActivityTimeline, URL: baseURL, Active: active == userProfileActivityTimeline},
		{Key: userProfileActivityTopics, URL: baseURL + "/" + userProfileActivityTopics, Active: active == userProfileActivityTopics},
		{Key: userProfileActivityLikes, URL: baseURL + "/" + userProfileActivityLikes, Active: active == userProfileActivityLikes},
		{Key: userProfileActivityFollowing, URL: baseURL + "/" + userProfileActivityFollowing, Active: active == userProfileActivityFollowing},
		{Key: userProfileActivityFollowers, URL: baseURL + "/" + userProfileActivityFollowers, Active: active == userProfileActivityFollowers},
	}
}

func buildUserLikes(refs []topicUserAction.LikedTopicRef) []page.UserLikePayload {
	ids := make([]uint64, 0, len(refs))
	for _, ref := range refs {
		if ref.TopicID > 0 {
			ids = append(ids, ref.TopicID)
		}
	}
	topicMap := topics.GetPointerMapByIds(ids)
	res := make([]page.UserLikePayload, 0, len(refs))
	for _, ref := range refs {
		topic := topicMap[ref.TopicID]
		if topic == nil || !topic.IsPublished() {
			continue
		}
		res = append(res, page.UserLikePayload{
			ID:      ref.ID,
			TopicID: ref.TopicID,
			Title:   topic.Title,
			URL:     urlconfig.PostDetail(ref.TopicID),
			LikedAt: ref.LikedAt.Format(time.DateTime),
		})
	}
	return res
}

func buildUserActivities(activities []*userActivities.Entity) []page.UserActivityPayload {
	res := make([]page.UserActivityPayload, 0, len(activities))
	replyByID := userActivityReplyMap(activities)
	for _, activity := range activities {
		if activity == nil {
			continue
		}
		contentPreview := activity.ContentPreview
		switch userActivities.ActionType(activity.Action) {
		case userActivities.ActionSignUp, userActivities.ActionFollow:
			contentPreview = ""
		}
		res = append(res, page.UserActivityPayload{
			ID:             activity.Id,
			Action:         activity.Action,
			SubjectType:    activity.SubjectType,
			SubjectID:      activity.SubjectId,
			ContentPreview: contentPreview,
			URL:            userActivityURL(activity, replyByID),
			Label:          userActivityLabel(activity.Action),
			CreatedAt:      activity.CreatedAt.Format(time.DateTime),
		})
	}
	return res
}

func userActivityReplyMap(activities []*userActivities.Entity) map[uint64]*posts.Entity {
	ids := make([]uint64, 0)
	seen := map[uint64]struct{}{}
	for _, activity := range activities {
		if activity == nil ||
			userActivities.ActionType(activity.Action) != userActivities.ActionComment ||
			activity.SubjectType != userActivities.SubjectPost ||
			activity.SubjectId == 0 {
			continue
		}
		if _, ok := seen[activity.SubjectId]; ok {
			continue
		}
		seen[activity.SubjectId] = struct{}{}
		ids = append(ids, activity.SubjectId)
	}

	return posts.GetMapByIds(ids)
}

func userActivityURL(activity *userActivities.Entity, replyByID map[uint64]*posts.Entity) string {
	if userActivities.ActionType(activity.Action) == userActivities.ActionComment && activity.SubjectType == userActivities.SubjectPost {
		if activity.SubjectId == 0 {
			return ""
		}
		post := replyByID[activity.SubjectId]
		if post == nil || post.TopicId == 0 {
			return ""
		}
		return urlconfig.PostDetailAt(post.TopicId, post.PostNo)
	}

	switch activity.SubjectType {
	case userActivities.SubjectTopic, userActivities.SubjectPost:
		if activity.SubjectId > 0 {
			return urlconfig.PostDetail(activity.SubjectId)
		}
	case userActivities.SubjectUser:
		if activity.SubjectId > 0 {
			return "/u/" + strconv.FormatUint(activity.SubjectId, 10)
		}
	}
	return ""
}

func userActivityLabel(action int) string {
	switch userActivities.ActionType(action) {
	case userActivities.ActionSignUp:
		return "signup"
	case userActivities.ActionPost:
		return "post"
	case userActivities.ActionLike:
		return "like"
	case userActivities.ActionFollow:
		return "follow"
	case userActivities.ActionComment:
		return "comment"
	default:
		return "default"
	}
}

func buildUserConnections(list []*users.EntityComplete) []page.UserConnectionPayload {
	res := make([]page.UserConnectionPayload, 0, len(list))
	for _, user := range list {
		if user == nil || user.Id == 0 {
			continue
		}
		res = append(res, page.UserConnectionPayload{
			ID:        user.Id,
			Username:  user.Username,
			Nickname:  user.Nickname,
			AvatarURL: user.GetWebAvatarUrl(),
			Bio:       user.Bio,
			URL:       "/u/" + strconv.FormatUint(user.Id, 10),
		})
	}
	return res
}

func buildUserMeta(c *gin.Context, user *vo.UserCard) page.Meta {
	description := user.Bio
	if description == "" {
		description = user.Signature
	}
	if description == "" {
		description = i18n.T(requestLang(c), "meta.userDesc", "username", user.Username, "site", siteTitle())
	}
	meta := page.Meta{
		Title:       pageTitle(user.Username),
		Description: description,
		Canonical:   component.GetBaseUri(c) + "/u/" + strconv.FormatUint(user.UserId, 10),
	}
	return meta
}

func buildCategoryPageProps(userID uint64, category *category.Entity, pageNum int, sort string, topics []*vo.TopicsSimpleVo, hasNext bool) page.CategoryPageProps {
	return page.CategoryPageProps{
		Category: page.CategoryHeaderPayload{
			ID:          category.Id,
			Name:        category.Name,
			Description: category.Desc,
			Icon:        category.Icon,
			Color:       category.Color,
			URL:         categoryURL(category),
		},
		Sort:   sort,
		Tabs:   buildCategoryTabs(category, sort),
		Topics: buildTrackedTopicPayloads(userID, topics),
		Pagination: buildTopicListPagination(pageNum, hasNext, func(nextPage int) string {
			return buildCategoryPageURL(category, sort, nextPage)
		}),
	}
}

func buildCategoryTabs(category *category.Entity, sort string) []page.TabPayload {
	return []page.TabPayload{
		{Key: "latest", URL: categorySortURL(category, "latest"), Active: sort == "" || sort == "latest"},
		{Key: "new", URL: categorySortURL(category, "new"), Active: sort == "new"},
	}
}

func categorySortURL(category *category.Entity, sort string) string {
	if sort == "" || sort == "latest" {
		return categoryURL(category)
	}
	return categoryURL(category) + "/l/" + url.PathEscape(sort)
}

func buildCategoryPageURL(category *category.Entity, sort string, pageNum int) string {
	if pageNum <= 0 {
		return ""
	}
	if pageNum == 1 {
		return categorySortURL(category, sort)
	}
	values := url.Values{}
	values.Set("page", strconv.Itoa(pageNum))
	return categorySortURL(category, sort) + "?" + values.Encode()
}

func buildCategoryMeta(c *gin.Context, category *category.Entity, pageNum int, sort string, hasNext bool) page.Meta {
	description := category.Desc
	if description == "" {
		description = i18n.T(requestLang(c), "meta.categoryDesc", "category", category.Name)
	}
	canonicalPath := categoryURL(category)
	if sort == "latest" && pageNum > 1 {
		canonicalPath = buildCategoryPageURL(category, sort, pageNum)
	}
	meta := page.Meta{
		Title:       pageTitle(category.Name),
		Description: description,
		Canonical:   component.GetBaseUri(c) + canonicalPath,
	}
	if pageNum > 1 {
		meta.PrevURL = buildCategoryPageURL(category, sort, pageNum-1)
	}
	if hasNext {
		meta.NextURL = buildCategoryPageURL(category, sort, pageNum+1)
	}
	return meta
}

func buildLinksPageProps(groups []pageConfig.FriendLinksGroup) page.LinksPageProps {
	res := make([]page.LinkGroupPayload, 0, len(groups))
	total := 0
	for _, group := range groups {
		links := make([]page.FriendLinkPayload, 0, len(group.Links))
		for _, link := range group.Links {
			if link.Status != 1 {
				continue
			}
			links = append(links, page.FriendLinkPayload{
				Name:    link.Name,
				Desc:    link.Desc,
				URL:     link.Url,
				LogoURL: link.LogoUrl,
			})
		}
		if len(links) == 0 {
			continue
		}
		total += len(links)
		res = append(res, page.LinkGroupPayload{
			Name:  group.Name,
			Emoji: group.Emoji,
			Color: group.Color,
			Links: links,
		})
	}
	return page.LinksPageProps{Groups: res, TotalCount: total}
}

func buildLinksMeta(c *gin.Context) page.Meta {
	lang := requestLang(c)
	return page.Meta{
		Title:       pageTitle(i18n.T(lang, "friendLinks")),
		Description: i18n.T(lang, "meta.friendLinksDesc", "site", siteTitle()),
		Canonical:   component.GetBaseUri(c) + "/links",
	}
}

func buildSponsorsPageProps(config pageConfig.SponsorsConfig, lang string) page.SponsorsPageProps {
	defaultConfig := defaultconfig.GetDefaultSponsorsConfig()
	sections := []page.SponsorSectionPayload{
		{Key: "diamond", Label: i18n.T(lang, "sponsors.tiers.diamond"), Tone: "diamond", Sponsors: buildSponsorPayloads(config.Sponsors.Level0)},
		{Key: "gold", Label: i18n.T(lang, "sponsors.tiers.gold"), Tone: "gold", Sponsors: buildSponsorPayloads(config.Sponsors.Level1)},
		{Key: "silver", Label: i18n.T(lang, "sponsors.tiers.silver"), Tone: "silver", Sponsors: buildSponsorPayloads(config.Sponsors.Level2)},
		{Key: "supporter", Label: i18n.T(lang, "sponsors.tiers.supporter"), Tone: "supporter", Sponsors: buildSponsorPayloads(config.Sponsors.Level3)},
	}
	visibleSections := make([]page.SponsorSectionPayload, 0, len(sections))
	total := 0
	for _, section := range sections {
		if len(section.Sponsors) == 0 {
			continue
		}
		total += len(section.Sponsors)
		visibleSections = append(visibleSections, section)
	}
	return page.SponsorsPageProps{
		Sections:   visibleSections,
		TotalCount: total,
		Content: page.SponsorsPageIntroPayload{
			Title:       sponsorText(config.Content.Title, defaultConfig.Content.Title),
			Description: sponsorText(config.Content.Description, defaultConfig.Content.Description),
		},
		Contact: page.SponsorsContactPayload{
			Title:       sponsorText(config.Contact.Title, defaultConfig.Contact.Title),
			Description: sponsorText(config.Contact.Description, defaultConfig.Contact.Description),
			ButtonText:  sponsorText(config.Contact.ButtonText, defaultConfig.Contact.ButtonText),
			ButtonLink:  sponsorText(config.Contact.ButtonLink, defaultConfig.Contact.ButtonLink),
		},
		Rules: buildSponsorsRules(config.Rules),
	}
}

func sponsorText(value string, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func buildSponsorsRules(items []pageConfig.SponsorsRule) []page.SponsorsRulePayload {
	if len(items) == 0 {
		items = defaultconfig.GetDefaultSponsorsConfig().Rules
	}
	res := make([]page.SponsorsRulePayload, 0, len(items))
	for _, item := range items {
		if item.Content == "" {
			continue
		}
		res = append(res, page.SponsorsRulePayload{Content: item.Content})
	}
	return res
}

func buildSponsorPayloads(items []pageConfig.SponsorItem) []page.SponsorPayload {
	res := make([]page.SponsorPayload, 0, len(items))
	for _, item := range items {
		if item.Name == "" {
			continue
		}
		res = append(res, page.SponsorPayload{
			Name:      item.Name,
			Message:   item.Message,
			Link:      item.Link,
			AvatarURL: sponsorAvatar(item.AvatarUrl),
		})
	}
	return res
}

func sponsorAvatar(avatar string) string {
	if avatar != "" {
		return avatar
	}
	return "/static/pic/default-avatar.webp"
}

func buildSponsorsMeta(c *gin.Context) page.Meta {
	lang := requestLang(c)
	return page.Meta{
		Title:       pageTitle(i18n.T(lang, "sponsors")),
		Description: i18n.T(lang, "meta.sponsorsDesc", "site", siteTitle()),
		Canonical:   component.GetBaseUri(c) + "/sponsors",
	}
}

func buildNotificationsPageProps(c *gin.Context) page.NotificationsPageProps {
	userID := component.LoginUserId(c)
	snapshot, ok := requestAccessSnapshot(c)
	if !ok {
		return page.NotificationsPageProps{Notifications: []page.NotificationPayload{}}
	}
	notifications, nextCursor, hasNext, _ := notificationservice.GetNotificationCursorListForAudience(userID, notificationservice.DefaultNotificationPageSize, 0, false, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
	unreadCount, _ := eventNotification.GetUnreadCountForAudience(userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
	items := BuildNotificationPayloads(notifications)
	return page.NotificationsPageProps{
		Total:         int64(len(items)),
		UnreadCount:   unreadCount,
		Notifications: items,
		Pagination: page.PaginationPayload{
			Page:     1,
			NextPage: lo.Ternary(hasNext, 2, 0),
			HasNext:  hasNext,
			NextURL:  fmt.Sprintf("/api/forum/notifications?filter=all&cursor=%d&limit=%d", nextCursor, notificationservice.DefaultNotificationPageSize),
		},
	}
}

func buildDraftPayloads(entities []*topics.Entity) []page.DraftPayload {
	categoryMap := hotdataserve.CategoryMap()
	items := make([]page.DraftPayload, 0, len(entities))
	for _, entity := range entities {
		if entity == nil {
			continue
		}
		categories := make([]page.TopicCategoryPayload, 0, len(entity.CategoryIds))
		for _, categoryID := range entity.CategoryIds {
			category, ok := categoryMap[categoryID]
			if !ok || category == nil {
				continue
			}
			categories = append(categories, page.TopicCategoryPayload{
				ID:    categoryID,
				Name:  category.Name,
				URL:   categoryURL(category),
				Color: category.Color,
			})
		}
		items = append(items, page.DraftPayload{
			ID:            entity.Id,
			Title:         entity.Title,
			Description:   entity.Excerpt,
			EditURL:       urlconfig.Publish() + "?id=" + strconv.FormatUint(entity.Id, 10),
			ReplyCount:    entity.ReplyCount,
			ViewCount:     entity.ViewCount,
			ProcessStatus: entity.ProcessStatus,
			UpdatedAt:     entity.UpdatedAt.Format(time.DateTime),
			CreatedAt:     entity.CreatedAt.Format(time.DateTime),
			Categories:    categories,
		})
	}
	return items
}

func buildDraftsPageProps(c *gin.Context) page.DraftsPageProps {
	userID := component.LoginUserId(c)
	drafts, _ := topics.GetDraftsByUserId(userID, 100)
	return page.DraftsPageProps{
		Total:  int64(len(drafts)),
		Drafts: buildDraftPayloads(drafts),
		Pagination: page.PaginationPayload{
			Page:     1,
			NextPage: 0,
			HasNext:  false,
			NextURL:  "",
		},
	}
}

func BuildNotificationPayloads(notifications []*eventNotification.Entity) []page.NotificationPayload {
	items := make([]page.NotificationPayload, 0, len(notifications))
	for _, notification := range notifications {
		if notification == nil {
			continue
		}
		items = append(items, BuildNotificationPayload(notification))
	}
	return items
}

func BuildNotificationPayload(notification *eventNotification.Entity) page.NotificationPayload {
	payload := notification.Payload
	item := page.NotificationPayload{
		ID:        notification.Id,
		EventType: notification.EventType,
		IsRead:    notification.IsRead,
		CreatedAt: notification.CreatedAt.Format(time.DateTime),
		Title:     notificationTitle(notification.EventType, payload),
		Content:   payload.Content,
		Actor: page.TopicAuthorPayload{
			ID:       payload.ActorId,
			Username: payload.ActorName,
		},
		Payload: payload,
	}
	if item.Actor.Username == "" && payload.Extra.FollowerName != "" {
		item.Actor.Username = payload.Extra.FollowerName
	}
	if payload.TopicId > 0 {
		topicURL := urlconfig.PostDetailAt(payload.TopicId, payload.PostNo)
		item.Topic = &page.NotificationTopicPayload{
			ID:    payload.TopicId,
			Title: payload.TopicTitle,
			URL:   topicURL,
		}
	}
	return item
}

func notificationTitle(eventType string, payload eventNotification.NotificationPayload) string {
	if payload.Title != "" {
		return payload.Title
	}
	if payload.TemplateKey != "" {
		return ""
	}
	switch eventType {
	case eventNotification.EventTypeComment:
		return ""
	case eventNotification.EventTypePostReply:
		return ""
	case eventNotification.EventTypeTopicPost:
		return ""
	case eventNotification.EventTypeFollow:
		return ""
	default:
		return ""
	}
}

func buildMessagesPageProps(c *gin.Context) page.MessagesPageProps {
	userID := component.LoginUserId(c)
	list, _ := chatservice.GetChatList(userID)
	return page.MessagesPageProps{
		Conversations:  list,
		SuggestedUsers: buildUserConnections(userFollow.GetFollowingList(userID, 1, 12)),
	}
}

func buildSettingsPageProps(user users.EntityComplete) page.SettingsPageProps {
	stats := userStatistics.Get(user.Id)
	files := hotdataserve.GetSiteSettingsConfigCache().EnabledAvatarFiles()
	presets := make([]page.AvatarPreset, 0, len(files))
	currentPreset := ""
	for _, file := range files {
		presets = append(presets, page.AvatarPreset{File: file, URL: users.AvatarFileURL(file)})
		if file == user.AvatarUrl {
			currentPreset = file
		}
	}
	return page.SettingsPageProps{
		AvatarPresets:     presets,
		CurrentPresetFile: currentPreset,
		Privacy:           page.PrivacySettingsPayload{ShowActivity: !user.HideActivity, ShowTopics: !user.HideTopics, ShowFollowing: !user.HideFollowing},
		User:              transform.User2UserDetailedVo(user),
		Stats: page.SettingsStatsPayload{
			TopicCount:        stats.TopicCount,
			ReplyCount:        stats.ReplyCount,
			FollowerCount:     stats.FollowerCount,
			FollowingCount:    stats.FollowingCount,
			LikeReceivedCount: stats.LikeReceivedCount,
			LikeGivenCount:    stats.LikeGivenCount,
			CollectionCount:   stats.CollectionCount,
			CreatedAt:         user.CreatedAt.Format(time.DateTime),
		},
		Tabs: []page.TabPayload{
			{Key: "profile", URL: "/settings", Active: true},
			{Key: "appearance", URL: "/settings?tab=appearance"},
			{Key: "account", URL: "/settings?tab=account"},
			{Key: "sessions", URL: "/settings?tab=sessions"},
			{Key: "mfa", URL: "/settings?tab=mfa"},
			{Key: "privacy", URL: "/settings?tab=privacy"},
			{Key: "notifications", URL: "/settings?tab=notifications"},
			{Key: "binding", URL: "/settings?tab=binding"},
			{Key: "applications", URL: "/settings?tab=applications"},
			{Key: "agent-tokens", URL: "/settings?tab=agent-tokens"},
		},
	}
}

func buildPublishPageProps(c *gin.Context, topicID uint64) (page.PublishPageProps, error) {
	userID := component.LoginUserId(c)
	actor, ok := requestAccessSnapshot(c)
	if !ok {
		return page.PublishPageProps{}, errors.New("access control unavailable")
	}
	everyone, err := accesscontrol.Resolve(0)
	if err != nil {
		return page.PublishPageProps{}, err
	}
	props := page.PublishPageProps{
		TopicID:   topicID,
		IsEditing: topicID > 0,
		Topic:     page.PublishTopicPayload{},
	}
	if topicID == 0 {
		props.Categories = buildPublishCategories(actor, everyone, nil)
		return props, nil
	}

	topic := topics.Get(topicID)
	if topic.Id == 0 || topic.UserId != userID || !actor.CanReadCategory(topic.MainCategoryId) {
		return props, errors.New("topic not found")
	}
	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 {
		firstPost, _ = posts.GetByTopicPostNoAtOrAfter(topic.Id, 1)
	}
	props.Topic = page.PublishTopicPayload{
		PostID:        firstPost.Id,
		OneboxHTML:    oneboxservice.EditorCards(&topic, &firstPost, userID),
		SourceVersion: firstPost.SourceVersion,
		Attachments:   firstPost.Attachments, Version: topic.ModerationVersion,
		Title:       topic.Title,
		Content:     firstPost.Content,
		CategoryIDs: topic.CategoryIds,
		TopicStatus: topic.Status,
	}
	props.Categories = buildPublishCategories(actor, everyone, topic.CategoryIds)
	return props, nil
}

func buildPublishCategories(actor accesscontrol.Snapshot, everyone accesscontrol.Snapshot, includeIDs []uint64) []page.PublishCategoryPayload {
	include := lo.SliceToMap(includeIDs, func(id uint64) (uint64, struct{}) { return id, struct{}{} })
	categories := hotdataserve.GetCategory()
	res := make([]page.PublishCategoryPayload, 0, len(categories))
	for _, category := range categories {
		if category == nil {
			continue
		}
		_, selected := include[category.Id]
		if !actor.CanCreateCategory(category.Id) && !selected {
			continue
		}
		res = append(res, page.PublishCategoryPayload{
			IsQuestion:   category.IsQuestion(),
			ID:           category.Id,
			Name:         category.Name,
			Color:        category.Color,
			IsRestricted: !everyone.CanReadCategory(category.Id),
			CanCreate:    actor.CanCreateCategory(category.Id),
		})
	}
	return res
}

func buildSearchPageProps(c *gin.Context, query string, pageNum int, sort string) page.SearchPageProps {
	const pageSize = 10
	props := page.SearchPageProps{
		QuestionFilter: questionFilter(c),
		Matches:        map[uint64]*searchservice.SearchMatch{},
		Query:          query,
		Sort:           sort,
		Topics:         []page.TopicPayload{},
		Pagination: page.PaginationPayload{
			Page: pageNum,
		},
	}
	if query == "" {
		return props
	}

	if pageNum < 1 {
		pageNum = 1
	}
	snapshot, ok := requestAccessSnapshot(c)
	if !ok {
		return props
	}
	var questionCategories []uint64
	if props.QuestionFilter != "all" {
		for _, c := range hotdataserve.GetCategory() {
			if c.IsQuestion() {
				questionCategories = append(questionCategories, c.Id)
			}
		}
	}
	result, err := searchservice.SearchTopics(searchservice.SearchRequest{
		QuestionCategories: questionCategories,
		QuestionFilter:     props.QuestionFilter,
		Query:              query,
		Sort:               sort,
		IncludeMatches:     true,
		Categories:         snapshot.ReadableCategoryIDs(),
		FilterByCategories: !snapshot.HasGlobalManage(),
		Limit:              pageSize,
		Offset:             (pageNum - 1) * pageSize,
	})
	if err != nil || result == nil {
		return props
	}

	ids := lo.Map(result.Results, func(item searchservice.SearchResult, _ int) uint64 {
		return item.ID
	})
	topicMap := topics.GetPointerMapByIds(ids)
	readableCategoryIDs := lo.SliceToMap(snapshot.ReadableCategoryIDs(), func(categoryID uint64) (uint64, struct{}) {
		return categoryID, struct{}{}
	})
	orderedTopics := filterCurrentSearchTopics(ids, topicMap, readableCategoryIDs, snapshot.HasGlobalManage())
	totalPageCount := totalPages(result.Total, pageSize)
	hasNext := pageNum < totalPageCount

	rows := transform.Topics2Vo(orderedTopics, hotdataserve.CategoryMap())
	hotdataserve.PopulateSolutionStatus(rows, "all")
	props.Topics = buildTopicPayloads(rows)
	searchMatches := make(map[uint64]*searchservice.SearchMatch, len(result.Results))
	for _, hit := range result.Results {
		if hit.Match != nil {
			searchMatches[hit.ID] = hit.Match
		}
	}
	for i := range props.Topics {
		topic := &props.Topics[i]
		if match := searchMatches[topic.ID]; match != nil {
			props.Matches[topic.ID] = match
			topic.URL = urlconfig.PostDetailAt(topic.ID, match.PostNo) + "#post-" + strconv.FormatUint(match.PostID, 10)
		}
	}
	props.Total = result.Total
	props.TotalPages = totalPageCount
	props.Pagination = buildPagePagination(pageNum, hasNext, func(nextPage int) string {
		return buildSearchURL(query, nextPage, sort)
	})
	applyQuestionFilter(props.QuestionFilter, nil, &props.Pagination)
	return props
}

func filterCurrentSearchTopics(ids []uint64, topicMap map[uint64]*topics.Entity, readableCategoryIDs map[uint64]struct{}, globalManage bool) []*topics.Entity {
	return lo.FilterMap(ids, func(id uint64, _ int) (*topics.Entity, bool) {
		topic, ok := topicMap[id]
		if !ok || topic == nil || !topic.IsPublished() {
			return nil, false
		}
		if !globalManage {
			if _, readable := readableCategoryIDs[topic.MainCategoryId]; !readable {
				return nil, false
			}
		}
		return topic, true
	})
}

func buildSearchURL(query string, pageNum int, sort string) string {
	values := url.Values{}
	if sort == "new" || sort == "updated" {
		values.Set("sort", sort)
	}
	if query != "" {
		values.Set("q", query)
	}
	if pageNum > 1 {
		values.Set("page", strconv.Itoa(pageNum))
	}
	encoded := values.Encode()
	if encoded == "" {
		return "/search"
	}
	return "/search?" + encoded
}

func parsePositiveInt(value string, fallback int) int {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

func questionFilter(c *gin.Context) string {
	switch filter := c.Query("qa"); filter {
	case "discussion", "question", "solved", "unsolved":
		return filter
	}
	return "all"
}

func applyQuestionFilter(filter string, tabs []page.TabPayload, p *page.PaginationPayload) {
	if filter == "all" {
		return
	}
	add := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil || raw == "" {
			return raw
		}
		q := u.Query()
		q.Set("qa", filter)
		u.RawQuery = q.Encode()
		return u.String()
	}
	for i := range tabs {
		tabs[i].URL = add(tabs[i].URL)
	}
	p.NextURL = add(p.NextURL)
}
