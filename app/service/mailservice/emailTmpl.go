package mailservice

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
	"gorm.io/gorm"
)

//go:embed activation-email.gohtml
var emailTemplate string
var emailTmpl *template.Template

//go:embed password-reset-email.gohtml
var passwordResetTemplate string
var passwordResetTmpl *template.Template

//go:embed registration-invitation-email.gohtml
var registrationInvitationTemplate string
var registrationInvitationTmpl *template.Template

//go:embed topic-summary.gohtml
var topicSummaryTemplate string
var topicSummaryTmpl *template.Template

func init() {
	emailTmpl = template.Must(template.New("activation").Parse(emailTemplate))
	passwordResetTmpl = template.Must(template.New("passwordReset").Parse(passwordResetTemplate))
	registrationInvitationTmpl = template.Must(template.New("registrationInvitation").Parse(registrationInvitationTemplate))
	topicSummaryTmpl = template.Must(template.New("topicSummary").Parse(topicSummaryTemplate))
}

func generateActivationEmailBody(username, token string, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	return renderMail("activation", map[string]any{
		"SiteName":       siteConfig.SiteName,
		"Username":       username,
		"ActivationLink": buildEmailActionURL(emailSiteBaseURL(siteConfig.SiteUrl), urlconfig.Activate(), token, locale...),
		"Lang":           lang,
		"T":              i18n.Func(lang),
	})
}

func generatePasswordResetEmailBody(username, token string, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	return renderMail("passwordReset", map[string]any{
		"Username":  username,
		"SiteName":  siteConfig.SiteName,
		"ResetLink": buildEmailActionURL(emailSiteBaseURL(siteConfig.SiteUrl), urlconfig.ResetPassword(), token, locale...),
		"Lang":      lang,
		"T":         i18n.Func(lang),
	})
}

func generateRegistrationInvitationEmailBody(code string, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	return renderMail("registrationInvitation", map[string]any{
		"SiteName":       siteConfig.SiteName,
		"InvitationLink": buildInvitationURL(emailSiteBaseURL(siteConfig.SiteUrl), code, locale...),
		"Lang":           lang,
		"T":              i18n.Func(lang),
	})
}

func generateTopicSummaryEmailBody(token string, views []map[string]any, locale ...string) (string, error) {
	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	lang := emailBodyLang(locale...)
	baseURL := emailSiteBaseURL(siteConfig.SiteUrl)

	// 生成带 token 的安全退订链接
	unsubscribeLink := fmt.Sprintf("%s/email/unsubscribe?token=%s&lang=%s", baseURL, url.QueryEscape(token), lang)

	return renderMail("topicSummary", map[string]any{
		"SiteName":        siteConfig.SiteName,
		"Topics":          views,
		"Lang":            lang,
		"T":               i18n.Func(lang),
		"UnsubscribeLink": unsubscribeLink,
	})
}

func emailSiteBaseURL(siteURL string) string {
	baseURL := strings.TrimSpace(siteURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(preferences.GetString("server.url", ""))
	}
	return strings.TrimRight(baseURL, "/")
}

func buildEmailActionURL(baseURL, actionPath, token string, locale ...string) string {
	cleanBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	cleanPath := "/" + strings.TrimLeft(actionPath, "/")
	actionURL := cleanBaseURL + cleanPath
	query := url.Values{}
	if lang := normalizeEmailLocale(locale...); lang != "" {
		query.Set("lang", lang)
	}
	query.Set("token", token)
	return actionURL + "?" + query.Encode()
}

func buildInvitationURL(baseURL, code string, locale ...string) string {
	cleanBaseURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	actionURL := cleanBaseURL + urlconfig.Login()
	query := url.Values{}
	query.Set("register", "true")
	query.Set("invitation", code)
	if lang := normalizeEmailLocale(locale...); lang != "" {
		query.Set("lang", lang)
	}
	return actionURL + "?" + query.Encode()
}

func BuildTopicSummaryURL(db *gorm.DB) {
	slog.Info("[Digest] 开始执行社区摘要发送任务")

	siteConfig := hotdataserve.GetSiteSettingsConfigCache()
	if siteConfig.SiteUrl == "" {
		slog.Error("[Digest] 无法读取站点配置")
		return
	}
	baseURL := strings.TrimRight(siteConfig.SiteUrl, "/")

	// 1. 查询最新文章
	query := topics.AgentTopicQuery{GlobalManage: true}
	rows, err := topics.ListAgentTopics(query, 5)
	if err != nil || len(rows) == 0 {
		slog.Info("[Digest] 暂无最新文章，跳过发送")
		return
	}

	// 2. 组装文章数据
	var topicsData []map[string]any
	for _, row := range rows {
		excerpt := ""
		if row.FirstPostId > 0 {
			firstPost, found, _ := posts.GetAgentPost(row.FirstPostId)
			if found {
				excerpt = generateExcerpt(firstPost.Content)
			}
		}

		// 绝对有分类，直接查
		categoryName := "默认分类"
		if cat := category.Get(row.MainCategoryId); cat.Id > 0 {
			categoryName = cat.Name
		}

		// 绝对有作者，获取作者名和头像
		authorName := "未知用户"
		avatarURL := ""
		if u, err := users.Get(row.UserId); err == nil && u.Id > 0 {
			authorName = u.Nickname
			if authorName == "" {
				authorName = u.Username
			}

			// 获取头像，如果是相对路径则拼接 baseURL
			avatarURL = u.GetWebAvatarUrl()
			if strings.HasPrefix(avatarURL, "/") {
				avatarURL = baseURL + avatarURL
			}
		}

		likeCount := 0
		replyCount := 0
		// 从主表查出完整的 Entity
		if topicEntity := topics.Get(row.Id); topicEntity.Id > 0 {
			likeCount = int(topicEntity.LikeCount)
			replyCount = int(topicEntity.ReplyCount)
		}

		topicsData = append(topicsData, map[string]any{
			"Title":        row.Title,
			"URL":          fmt.Sprintf("%s/p/post/%d/1", baseURL, row.Id),
			"Excerpt":      excerpt,
			"CategoryName": categoryName,
			"AuthorName":   authorName,
			"AvatarURL":    avatarURL,
			"CreatedAt":    row.CreatedAt.Format("01月02日"),
			"LikeCount":    likeCount,
			"ReplyCount":   replyCount,
		})
	}

	// 3. 获取有效用户 (已激活、邮箱非空、且未退订摘要)
	var userList []users.EntityComplete
	err = db.Where("is_activated = ? AND email <> '' AND is_unsubscribed_summary = ?", users.ActivationSuccess, false).Find(&userList).Error
	if err != nil || len(userList) == 0 {
		slog.Error("[Digest] 获取用户列表失败或用户为空", "err", err)
		return
	}

	userIds := make([]uint64, 0, len(userList))
	for _, u := range userList {
		userIds = append(userIds, u.Id)
	}

	// 4. 查询最后活跃时间
	usList := userStatistics.GetByUserIds(userIds)
	usMap := make(map[uint64]time.Time)
	for _, us := range usList {
		usMap[us.UserId] = us.LastActiveTime
	}

	now := time.Now()
	LastActiveDay := preferences.GetInt("emailsummary.noticedays", "10")
	DaysAgo := now.AddDate(0, 0, -LastActiveDay)
	targetUsersCount := 0

	// 5. 筛选并推入异步队列
	for _, u := range userList {
		// 判断是否该发
		shouldSend := false
		lastActive, hasStat := usMap[u.Id]
		if !hasStat || lastActive.Before(DaysAgo) {
			shouldSend = true
		}

		if shouldSend {
			targetUsersCount++

			// 【新增】如果没有 Token，则生成一个并入库
			userToken := u.UnsubscribeToken
			if userToken == "" {
				// 生成 16 字节的随机串
				b := make([]byte, 16)
				_, _ = rand.Read(b)
				userToken = hex.EncodeToString(b)

				// 存入数据库
				db.Model(&users.EntityComplete{}).Where("id = ?", u.Id).Update("unsubscribe_token", userToken)
			}

			dataBytes, _ := json.Marshal(topicsData)
			task := EmailTask{
				To:    u.Email,
				Type:  EmailTypeTopicSummary,
				Data:  string(dataBytes),
				Token: userToken, // 把生成的安全 Token 放这里传过去
			}
			if err := AddToQueue(task); err != nil {
				slog.Error("[Digest] 任务入队失败", "email", u.Email, "err", err)
			}
		}
	}
}

func generateExcerpt(content string) string {
	content = strings.ReplaceAll(content, "\n", " ")
	content = strings.ReplaceAll(content, "\r", "")
	content = strings.ReplaceAll(content, "#", "")
	content = strings.ReplaceAll(content, "*", "")
	content = strings.ReplaceAll(content, ">", "")

	runes := []rune(strings.TrimSpace(content))
	if len(runes) > 80 {
		return string(runes[:80]) + "..."
	}
	return string(runes)
}

func emailBodyLang(locale ...string) string {
	if lang := normalizeEmailLocale(locale...); lang != "" {
		return lang
	}
	return i18n.Fallback
}

func normalizeEmailLocale(locale ...string) string {
	if len(locale) == 0 || strings.TrimSpace(locale[0]) == "" {
		return ""
	}
	return i18n.Normalize(locale[0])
}
