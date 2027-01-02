package page

import (
	"encoding/json"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

type LayoutPayload struct {
	Icons   map[string]json.RawMessage `json:"icons"`
	Site    SitePayload                `json:"site"`
	Viewer  ViewerPayload              `json:"viewer"`
	Header  []NavItemPayload           `json:"header"`
	Sidebar SidebarPayload             `json:"sidebar"`
	Footer  FooterPayload              `json:"footer"`
	Unread  UnreadStatusPayload        `json:"unread"`
	Theme   ThemePayload               `json:"theme"`
}

type ThemePayload struct {
	Enabled    bool              `json:"enabled"`
	Href       string            `json:"href,omitempty"`
	Colors     map[string]string `json:"colors,omitempty"`
	Current    string            `json:"current"`
	ThemeColor string            `json:"themeColor"`
}

type UnreadStatusPayload struct {
	Notifications     bool `json:"notifications"`
	Messages          bool `json:"messages"`
	ModerationReports bool `json:"moderationReports"`
}

type SitePayload struct {
	DefaultLocale   string `json:"defaultLocale"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Logo            string `json:"logo"`
	TouchIcon       string `json:"touchIcon,omitempty"`
	Favicon         string `json:"favicon"`
	ExternalLinks   string `json:"externalLinks,omitempty"`
	ImageUploadMode string `json:"imageUploadMode"`
	BrandType       string `json:"brandType"`
	BrandText       string `json:"brandText"`
	BrandImage      string `json:"brandImage"`
}

type ViewerPayload struct {
	InteractionMail           bool       `json:"interactionMail,omitempty"`
	TrustLevel                int16      `json:"trustLevel"`
	RestrictionStatus         string     `json:"restrictionStatus"`
	RestrictionUntil          *time.Time `json:"restrictionUntil"`
	RestrictionReason         string     `json:"restrictionReason"`
	ID                        uint64     `json:"id"`
	Username                  string     `json:"username"`
	Nickname                  string     `json:"nickname"`
	Email                     string     `json:"email"`
	AvatarURL                 string     `json:"avatarUrl"`
	IsAuthenticated           bool       `json:"isAuthenticated"`
	CanAccessAdmin            bool       `json:"canAccessAdmin"`
	IsModerator               bool       `json:"isModerator"`
	RequiresEmailVerification bool       `json:"requiresEmailVerification"`
	AdminPermissions          []uint64   `json:"adminPermissions"`
}

type NavItemPayload struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	I18nLabel string `json:"i18nLabel,omitempty"`
	URL       string `json:"url"`
	Icon      string `json:"icon,omitempty"`
}

type CategoryNavPayload struct {
	ID    uint64 `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url"`
	Color string `json:"color"`
	Icon  string `json:"icon,omitempty"`
}

type SidebarGroupPayload struct {
	Key       string           `json:"key"`
	Title     string           `json:"title"`
	I18nLabel string           `json:"i18nLabel,omitempty"`
	Items     []NavItemPayload `json:"items"`
}

type SidebarPayload struct {
	Main              []NavItemPayload      `json:"main,omitempty"`
	Resources         []NavItemPayload      `json:"resources,omitempty"`
	HiddenSystemLinks []string              `json:"hiddenSystemLinks,omitempty"`
	Groups            []SidebarGroupPayload `json:"groups,omitempty"`
	Categories        []CategoryNavPayload  `json:"categories"`
	ActiveKey         string                `json:"activeKey"`
}

type FooterPayload struct {
	Links   []pageConfig.FooterItem `json:"links"`
	Primary []string                `json:"primary"`
}
