package forum

import (
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/resource"
)

var emailTemplate = sync.OnceValues(func() (*template.Template, error) {
	return template.ParseFS(resource.GetTemplateFS(), "templates/view/unsubscribe.gohtml")
})

// UnsubscribeData 页面数据
type UnsubscribeData struct {
	Title       string
	Message     string
	Success     bool
	Description string
	SiteName    string
	BrandType   string
	BrandText   string
	BrandImage  string
}

// PageContext 模板渲染上下文
type PageContext struct {
	Data UnsubscribeData
	T    func(string, ...any) string
	Lang string
}

// UnsubscribeEmail 退订处理函数（无需登录）
func UnsubscribeEmail(c *gin.Context) {
	token := c.Query("token")

	success := false
	messageKey := "unsubscribe.fail.expired"

	if token == "" {
		messageKey = "unsubscribe.fail.invalid_token"
	} else {
		db := dbconnect.Connect()
		result := db.Model(&users.EntityComplete{}).
			Where("unsubscribe_token = ?", token).
			Update("is_unsubscribed_summary", true)

		if result.Error == nil && result.RowsAffected > 0 {
			success = true
			messageKey = "unsubscribe.success.message"
		}
	}

	renderEmailPage(c, success, messageKey, true)
}

// ResubscribeEmail 重新订阅处理函数（需登录）
func ResubscribeEmail(c *gin.Context) {
	userId := component.LoginUserId(c)
	if userId == 0 {
		redirectGuestToLogin(c)
		return
	}

	db := dbconnect.Connect()

	// 1. 先查出用户当前的状态
	var user users.EntityComplete
	if err := db.Select("is_unsubscribed_summary").Where("id = ?", userId).First(&user).Error; err != nil {
		// 如果查不到用户，走通用失败页
		renderEmailPage(c, false, "unsubscribe.fail.expired", false)
		return
	}

	// 2. 如果用户本来就是订阅状态，直接返回“无需重复订阅”的成功提示
	if !user.IsUnsubscribedSummary {
		renderEmailPage(c, true, "unsubscribe.already_subscribed", false)
		return
	}

	// 3. 如果确实退订了，则更新为订阅状态
	result := db.Model(&users.EntityComplete{}).
		Where("id = ?", userId).
		Update("is_unsubscribed_summary", false)

	success := false
	messageKey := "unsubscribe.fail.expired"

	if result.Error == nil && result.RowsAffected > 0 {
		success = true
		messageKey = "unsubscribe.subscribe_success"
	}

	renderEmailPage(c, success, messageKey, false)
}

// renderEmailPage 渲染统一的成功/失败结果页
func renderEmailPage(c *gin.Context, success bool, messageKey string, isUnsubscribe bool) {
	lang := component.RequestLang(c)
	tr := i18n.Func(lang)

	title := tr("unsubscribe.fail.title")
	description := tr("unsubscribe.fail.expired_desc")

	if success {
		if isUnsubscribe {
			title = tr("unsubscribe.success.title")
			description = tr("unsubscribe.success.description")
		} else {
			if messageKey == "unsubscribe.already_subscribed" {
				// 处理本来就已经订阅的情况
				title = tr("unsubscribe.already_subscribed_title")
				description = tr("unsubscribe.already_subscribed_desc")
			} else {
				// 正常重新订阅成功的情况
				title = tr("unsubscribe.subscribe_title")
				description = tr("unsubscribe.subscribe_description")
			}
		}
	} else if messageKey == "unsubscribe.fail.invalid_token" {
		description = tr("unsubscribe.fail.invalid_token_desc")
	}

	tmpl, err := emailTemplate()
	if err != nil {
		slog.Error("parse email template failed", "err", err)
		c.String(http.StatusInternalServerError, "page unavailable")
		return
	}

	site := hotdataserve.GetSiteSettingsConfigCache()
	chrome := hotdataserve.GetSiteChromeConfigCache()
	siteName := strings.TrimSpace(site.SiteName)
	if siteName == "" {
		siteName = defaultconfig.GetDefaultSiteSettingsConfig().SiteName
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Header("Referrer-Policy", "no-referrer")

	if err = tmpl.Execute(c.Writer, PageContext{
		Data: UnsubscribeData{
			Title:       title,
			Message:     tr(messageKey),
			Success:     success,
			Description: description,
			SiteName:    siteName,
			BrandType:   chrome.BrandType,
			BrandText:   chrome.BrandText,
			BrandImage:  chrome.BrandImage,
		},
		T:    tr,
		Lang: lang,
	}); err != nil {
		slog.Error("render email template failed", "err", err)
	}
}
