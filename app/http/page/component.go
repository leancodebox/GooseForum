// Package page defines the data shared by page handlers, HTML views and the React client.
package page

const Version = "1.0"

type Component string

const (
	Home          Component = "home.index"
	Topic         Component = "topic.detail"
	User          Component = "user.profile"
	Category      Component = "category.index"
	Categories    Component = "categories.index"
	Members       Component = "members.index"
	Links         Component = "links.index"
	Sponsors      Component = "sponsors.index"
	Notifications Component = "notifications.index"
	Messages      Component = "messages.index"
	Drafts        Component = "drafts.index"
	Moderation    Component = "moderation.index"
	Settings      Component = "settings.index"
	AccessGroups  Component = "access-groups.index"
	ThemePreview  Component = "theme.preview"
	Publish       Component = "publish.index"
	Search        Component = "search.index"
	Login         Component = "auth.login"
	ResetPassword Component = "auth.resetPassword"
	OIDCConsent   Component = "auth.oidcConsent"
	Error         Component = "error.index"
	Admin         Component = "admin.shell"
)
