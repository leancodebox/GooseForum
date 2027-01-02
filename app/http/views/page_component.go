package views

import (
	"slices"

	"github.com/leancodebox/GooseForum/app/http/page"
)

const (
	appShellTemplate  = "app_shell.gohtml"
	agreementTemplate = "agreement.gohtml"
)

var pageTemplates = map[page.Component]string{
	page.Home:          "home.gohtml",
	page.Topic:         "topic.gohtml",
	page.User:          "user.gohtml",
	page.Category:      "category.gohtml",
	page.Categories:    "categories.gohtml",
	page.Members:       "members.gohtml",
	page.Links:         "links.gohtml",
	page.Sponsors:      "sponsors.gohtml",
	page.Notifications: appShellTemplate,
	page.Messages:      appShellTemplate,
	page.Drafts:        appShellTemplate,
	page.Moderation:    appShellTemplate,
	page.Settings:      appShellTemplate,
	page.AccessGroups:  appShellTemplate,
	page.ThemePreview:  appShellTemplate,
	page.Publish:       appShellTemplate,
	page.Search:        appShellTemplate,
	page.Login:         appShellTemplate,
	page.ResetPassword: appShellTemplate,
	page.OIDCConsent:   appShellTemplate,
	page.Error:         "error.gohtml",
	page.Admin:         "admin.gohtml",
}

func requiredTemplates() []string {
	names := []string{agreementTemplate}
	for _, name := range pageTemplates {
		names = append(names, name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}
