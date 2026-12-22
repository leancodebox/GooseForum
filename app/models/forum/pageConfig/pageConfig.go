package pageConfig

import (
	"strings"
	"time"
)

const tableName = "page_config"
const pid = "id"
const filedPageType = "page_type"

type Entity struct {
	Id        uint64    `gorm:"primaryKey;column:id;autoIncrement;not null;" json:"id"`                              // 主键
	PageType  string    `gorm:"column:page_type;uniqueIndex;type:varchar(128);not null;default:'';" json:"pageType"` // 页面类型
	Config    string    `gorm:"column:config;type:text;" json:"content"`                                             //
	CreatedAt time.Time `gorm:"column:created_at;index;autoCreateTime;<-:create;" json:"createdAt"`                  //
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime;" json:"updatedAt"`
}

// func (itself *Entity) BeforeSave(tx *gorm.DB) (err error) {}
// func (itself *Entity) BeforeCreate(tx *gorm.DB) (err error) {}
// func (itself *Entity) AfterCreate(tx *gorm.DB) (err error) {}
// func (itself *Entity) BeforeUpdate(tx *gorm.DB) (err error) {}
// func (itself *Entity) AfterUpdate(tx *gorm.DB) (err error) {}
// func (itself *Entity) AfterSave(tx *gorm.DB) (err error) {}
// func (itself *Entity) BeforeDelete(tx *gorm.DB) (err error) {}
// func (itself *Entity) AfterDelete(tx *gorm.DB) (err error) {}
// func (itself *Entity) AfterFind(tx *gorm.DB) (err error) {}

func (itself *Entity) TableName() string {
	return tableName
}

const (
	FriendShipLinks                   = `friendShipLinks`
	SponsorsPage                      = `sponsors`
	SiteSettings                      = `siteSettings`
	EmailSettings                     = `emailSetting`
	Announcement                      = `announcement`
	SecuritySettings                  = `securitySettings`
	PostingSettings                   = `postingSettings`
	HttpNotify                        = `httpNotify`
	SEO                               = "seo"
	OAuthSettings                     = `oauthSettings`
	OIDCProvider                      = `oidcProviderSettings`
	SiteTheme                         = `siteTheme`
	SiteChrome                        = `siteChrome`
	Version                           = `version`
	Migration                         = `migration`
	TrustSettingsBeforeSharedCooldown = "trustSettingsBeforeSharedCooldown"
	SensitiveWordSettings             = `sensitiveWordSettings`
)

type LinkItem struct {
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	Url     string `json:"url"`
	LogoUrl string `json:"logoUrl"`
	Status  int    `json:"status"`
}

type FriendLinksGroup struct {
	Name  string     `json:"name,omitempty"`
	Emoji string     `json:"emoji,omitempty"`
	Color string     `json:"color,omitempty"`
	Links []LinkItem `json:"links"`
}

type FooterItem struct {
	Name string `json:"name"`
	Url  string `json:"url"`
}

type PItem struct {
	Content string `json:"content"`
}

type SponsorItem struct {
	Link      string `json:"link"`
	Message   string `json:"message"`
	AvatarUrl string `json:"avatarUrl"`
	Name      string `json:"name"`
}

type Sponsors struct {
	Level0 []SponsorItem `json:"level0"`
	Level1 []SponsorItem `json:"level1"`
	Level2 []SponsorItem `json:"level2"`
	Level3 []SponsorItem `json:"level3"`
}

type SponsorsConfig struct {
	Sponsors Sponsors          `json:"sponsors"`
	Content  SponsorsPageIntro `json:"content"`
	Contact  SponsorsContact   `json:"contact"`
	Rules    []SponsorsRule    `json:"rules"`
}

type SponsorsPageIntro struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type SponsorsContact struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	ButtonText  string `json:"buttonText"`
	ButtonLink  string `json:"buttonLink"`
}

type SponsorsRule struct {
	Content string `json:"content"`
}

// SiteSettingsConfig 站点设置配置
type AvatarOption struct {
	File    string `json:"file"`
	Enabled bool   `json:"enabled"`
}

const DefaultMaxConcurrentEventPolls = 1024

type SiteIconImages struct {
	Favicon string `json:"favicon"`
	Touch   string `json:"touch"`
	Small   string `json:"small"`
	Large   string `json:"large"`
}

type SiteSettingsConfig struct {
	SiteIcon                *SiteIconImages `json:"siteIcon,omitempty"`
	MaxConcurrentEventPolls int             `json:"maxConcurrentEventPolls,omitempty" binding:"omitempty,min=1"`
	DefaultLocale           string          `json:"defaultLocale"`
	AvatarPool              []AvatarOption  `json:"avatarPool"`
	// 站点基本信息
	SiteName             string `json:"siteName"`
	DisableDefaultAvatar bool   `json:"disableDefaultAvatar"`
	DefaultAvatarFile    string `json:"defaultAvatarFile"`
	SiteLogo             string `json:"siteLogo"`
	SiteDescription      string `json:"siteDescription"`
	SiteKeywords         string `json:"siteKeywords"`
	SiteUrl              string `json:"siteUrl"`
	SiteEmail            string `json:"siteEmail"`
	ExternalLinks        string `json:"externalLinks"`
}

type OIDCProviderSettingsConfig struct {
	Enabled bool `json:"enabled"`
}

type FooterInfo struct {
	Primary []PItem      `json:"primary"`
	List    []FooterItem `json:"list"`
}

type SiteChromeConfig struct {
	Header                   []ChromeItem  `json:"header"`
	MainMenu                 []ChromeItem  `json:"mainMenu"`
	Resources                []ChromeItem  `json:"resources"`
	HiddenSidebarSystemLinks []string      `json:"hiddenSidebarSystemLinks,omitempty"`
	SidebarGroups            []ChromeGroup `json:"sidebarGroups"`
	FooterInfo               FooterInfo    `json:"footerInfo"`
	BrandType                string        `json:"brandType"`
	BrandText                string        `json:"brandText"`
	BrandImage               string        `json:"brandImage"`
}

type ChromeItem struct {
	ID        string `json:"id"`
	Enabled   bool   `json:"enabled"`
	Type      string `json:"type"`
	Label     string `json:"label"`
	I18nLabel string `json:"i18nLabel"`
	URL       string `json:"url"`
	Icon      string `json:"icon,omitempty"`
}

type ChromeGroup struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	I18nLabel string       `json:"i18nLabel"`
	Items     []ChromeItem `json:"items"`
}

// MailSettingsConfig 邮件设置配置
type MailSettingsConfig struct {
	Interaction *Interaction `json:"interaction,omitempty"`
	// SMTP服务器设置
	EnableMail   bool   `json:"enableMail"`
	SmtpHost     string `json:"smtpHost"`
	SmtpPort     int    `json:"smtpPort"`
	UseSSL       bool   `json:"useSSL"`
	SmtpUsername string `json:"smtpUsername"`
	SmtpPassword string `json:"smtpPassword"`
	FromName     string `json:"fromName"`
	FromEmail    string `json:"fromEmail"`
}

type RegistrationCaptcha struct {
	Difficulty     string   `json:"difficulty,omitempty"`
	Provider       string   `json:"provider"`
	SiteKey        string   `json:"siteKey,omitempty"`
	Secret         string   `json:"secret,omitempty"`
	ScoreThreshold *float64 `json:"scoreThreshold,omitempty"`
}

type SecurityAndRegistration struct {
	RegistrationCaptcha     *RegistrationCaptcha `json:"registrationCaptcha,omitempty"`
	EnableSignup            bool                 `json:"enableSignup"`
	InviteOnly              bool                 `json:"inviteOnly"`
	EnableEmailVerification bool                 `json:"enableEmailVerification"`
	AllowedDomains          []string             `json:"allowedDomains"`
	RegistrationIPLimit     int                  `json:"registrationIPLimit"`
	RegistrationEmailLimit  int                  `json:"registrationEmailLimit"`
	RegistrationGlobalLimit int                  `json:"registrationGlobalLimit"`
}

// SensitiveWordConfig controls automatic content moderation.
type SensitiveWordConfig struct {
	Provider string `json:"provider,omitempty"`
	URL      string `json:"url,omitempty"`
	Token    string `json:"token,omitempty"`
	Enabled  bool   `json:"enabled"`
	Mode     string `json:"mode"`
}

const (
	ModerationAfterReview       = "after_review"
	ModerationVisibleThenReview = "visible_then_review"
)

// OAuthSettingsConfig stores credentials for built-in providers and
// user-defined OpenID Connect providers. Callback URLs are derived from the
// site URL and are deliberately not persisted.
type OAuthSettingsConfig struct {
	GitHub  OAuthProviderConfig  `json:"github"`
	Google  OAuthProviderConfig  `json:"google"`
	Discord OAuthProviderConfig  `json:"discord"`
	Custom  []OIDCProviderConfig `json:"custom"`
}

type OAuthProviderConfig struct {
	Enabled      bool   `json:"enabled"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

type OIDCProviderConfig struct {
	Key          string   `json:"key"`
	DisplayName  string   `json:"displayName"`
	Enabled      bool     `json:"enabled"`
	ClientID     string   `json:"clientId"`
	ClientSecret string   `json:"clientSecret"`
	DiscoveryURL string   `json:"discoveryUrl"`
	Scopes       []string `json:"scopes"`
}

type AttachmentSettings struct {
	Enabled         bool     `json:"enabled"`
	MaxFileSizeKb   int      `json:"maxFileSizeKb"`
	MaxFilesPerPost int      `json:"maxFilesPerPost"`
	Extensions      []string `json:"extensions"`
}

type DiscussionSettings struct {
	AllowAuthorClose bool `json:"allowAuthorClose"`
}

const MaxOneboxPerPost = 10

type OneboxLimits struct {
	AuthorPerMinute int `json:"authorPerMinute"`
	GlobalPerMinute int `json:"globalPerMinute"`
	HostPerMinute   int `json:"hostPerMinute"`
	HostPerSecond   int `json:"hostPerSecond"`
	Concurrency     int `json:"concurrency"`
	RequestSeconds  int `json:"requestSeconds"`
	CaptureSeconds  int `json:"captureSeconds"`
	CacheMinutes    int `json:"cacheMinutes"`
	FailureSeconds  int `json:"failureSeconds"`
	DeniedSeconds   int `json:"deniedSeconds"`
	CooldownSeconds int `json:"cooldownSeconds"`
}

func DefaultOneboxLimits() OneboxLimits {
	return OneboxLimits{
		AuthorPerMinute: 6,
		GlobalPerMinute: 60,
		HostPerMinute:   12,
		HostPerSecond:   4,
		Concurrency:     4,
		RequestSeconds:  8,
		CaptureSeconds:  12,
		CacheMinutes:    10,
		FailureSeconds:  30,
		DeniedSeconds:   300,
		CooldownSeconds: 60,
	}
}

func (v OneboxLimits) Valid() bool {
	return v.AuthorPerMinute >= 1 && v.AuthorPerMinute <= 60 &&
		v.GlobalPerMinute >= 1 && v.GlobalPerMinute <= 300 &&
		v.HostPerMinute >= 1 && v.HostPerMinute <= 60 &&
		v.HostPerSecond >= 1 && v.HostPerSecond <= 10 &&
		v.Concurrency >= 1 && v.Concurrency <= 8 &&
		v.RequestSeconds >= 1 && v.RequestSeconds <= 15 &&
		v.CaptureSeconds >= 1 && v.CaptureSeconds <= 30 &&
		v.CacheMinutes >= 1 && v.CacheMinutes <= 1440 &&
		v.FailureSeconds >= 5 && v.FailureSeconds <= 3600 &&
		v.DeniedSeconds >= 30 && v.DeniedSeconds <= 86400 &&
		v.CooldownSeconds >= 60 && v.CooldownSeconds <= 3600
}

func (o OneboxSettings) EffectiveLimits() OneboxLimits {
	if o.Limits == nil || !o.Limits.Valid() {
		return DefaultOneboxLimits()
	}
	return *o.Limits
}

type OneboxSettings struct {
	Limits         *OneboxLimits `json:"limits,omitempty"`
	Enabled        bool          `json:"enabled"`
	AllowAll       bool          `json:"allowAll"`
	Domains        []string      `json:"domains"`
	BlockedDomains []string      `json:"blockedDomains"`
	Cards          *bool         `json:"cards,omitempty"`
	InlineTitles   *bool         `json:"inlineTitles,omitempty"`
	MaxPerPost     int           `json:"maxPerPost,omitempty"`
}

type PostingContent struct {
	Onebox        OneboxSettings     `json:"onebox"`
	Discussion    DiscussionSettings `json:"discussion"`
	Attachments   AttachmentSettings `json:"attachments"`
	ExternalLinks struct {
		Enabled   bool     `json:"enabled"`
		Whitelist []string `json:"whitelist"`
	} `json:"externalLinks"`
	TextControl struct {
		MinPostLength  int `json:"minPostLength"`
		MaxPostLength  int `json:"maxPostLength"`
		MinTitleLength int `json:"minTitleLength"`
		MaxTitleLength int `json:"maxTitleLength"`
	} `json:"textControl"`
	UploadControl struct {
		AllowAttachments     bool     `json:"allowAttachments"`
		AuthorizedExtensions []string `json:"authorizedExtensions"`
		MaxAttachmentSizeKb  int      `json:"maxAttachmentSizeKb"`
	} `json:"uploadControl"`
}

type SEOConfig struct {
	IndexNow IndexNowConfig `json:"indexNow"`
}
type IndexNowConfig struct {
	Enabled bool   `json:"enabled"`
	Key     string `json:"key"`
}

type HttpNotifyConfig struct {
	Enabled   bool                 `json:"enabled"`
	Endpoints []HttpNotifyEndpoint `json:"endpoints"`
}

type HttpNotifyEndpoint struct {
	Id                 string   `json:"id"`
	Name               string   `json:"name"`
	Enabled            bool     `json:"enabled"`
	URL                string   `json:"url"`
	Secret             string   `json:"secret"`
	Events             []string `json:"events"`
	TimeoutSeconds     int      `json:"timeoutSeconds"`
	FailureCount       int      `json:"failureCount"`
	LastError          string   `json:"lastError"`
	AbnormalTerminated bool     `json:"abnormalTerminated"`
}

type SiteThemeConfig struct {
	Version     int                   `json:"version"`
	Enabled     bool                  `json:"enabled"`
	Themes      []SiteThemeDefinition `json:"themes"`
	Prepublish  *SiteThemePrepublish  `json:"prepublish,omitempty"`
	PublishedAt string                `json:"publishedAt,omitempty"`
}

type SiteThemeTokens struct {
	ColorBase100          string `json:"color-base-100"`
	ColorBase200          string `json:"color-base-200"`
	ColorBase300          string `json:"color-base-300"`
	ColorBaseContent      string `json:"color-base-content"`
	ColorIconMuted        string `json:"color-icon-muted"`
	ColorLine             string `json:"color-line"`
	ColorPrimary          string `json:"color-primary"`
	ColorPrimaryContent   string `json:"color-primary-content"`
	ColorSecondary        string `json:"color-secondary"`
	ColorSecondaryContent string `json:"color-secondary-content"`
	ColorAccent           string `json:"color-accent"`
	ColorAccentContent    string `json:"color-accent-content"`
	ColorNeutral          string `json:"color-neutral"`
	ColorNeutralContent   string `json:"color-neutral-content"`
	ColorInfo             string `json:"color-info"`
	ColorInfoContent      string `json:"color-info-content"`
	ColorSuccess          string `json:"color-success"`
	ColorSuccessContent   string `json:"color-success-content"`
	ColorWarning          string `json:"color-warning"`
	ColorWarningContent   string `json:"color-warning-content"`
	ColorError            string `json:"color-error"`
	ColorErrorContent     string `json:"color-error-content"`
	RadiusSelector        string `json:"radius-selector"`
	RadiusField           string `json:"radius-field"`
	RadiusBox             string `json:"radius-box"`
	SizeSelector          string `json:"size-selector"`
	SizeField             string `json:"size-field"`
	Border                string `json:"border"`
	Depth                 string `json:"depth"`
}

func (tokens *SiteThemeTokens) NormalizeFrom(defaults SiteThemeTokens) {
	tokens.ColorBase100 = normalizeSiteThemeTokenValue(tokens.ColorBase100, defaults.ColorBase100)
	tokens.ColorBase200 = normalizeSiteThemeTokenValue(tokens.ColorBase200, defaults.ColorBase200)
	tokens.ColorBase300 = normalizeSiteThemeTokenValue(tokens.ColorBase300, defaults.ColorBase300)
	tokens.ColorBaseContent = normalizeSiteThemeTokenValue(tokens.ColorBaseContent, defaults.ColorBaseContent)
	tokens.ColorIconMuted = normalizeSiteThemeTokenValue(tokens.ColorIconMuted, defaults.ColorIconMuted)
	tokens.ColorLine = normalizeSiteThemeTokenValue(tokens.ColorLine, defaults.ColorLine)
	tokens.ColorPrimary = normalizeSiteThemeTokenValue(tokens.ColorPrimary, defaults.ColorPrimary)
	tokens.ColorPrimaryContent = normalizeSiteThemeTokenValue(tokens.ColorPrimaryContent, defaults.ColorPrimaryContent)
	tokens.ColorSecondary = normalizeSiteThemeTokenValue(tokens.ColorSecondary, defaults.ColorSecondary)
	tokens.ColorSecondaryContent = normalizeSiteThemeTokenValue(tokens.ColorSecondaryContent, defaults.ColorSecondaryContent)
	tokens.ColorAccent = normalizeSiteThemeTokenValue(tokens.ColorAccent, defaults.ColorAccent)
	tokens.ColorAccentContent = normalizeSiteThemeTokenValue(tokens.ColorAccentContent, defaults.ColorAccentContent)
	tokens.ColorNeutral = normalizeSiteThemeTokenValue(tokens.ColorNeutral, defaults.ColorNeutral)
	tokens.ColorNeutralContent = normalizeSiteThemeTokenValue(tokens.ColorNeutralContent, defaults.ColorNeutralContent)
	tokens.ColorInfo = normalizeSiteThemeTokenValue(tokens.ColorInfo, defaults.ColorInfo)
	tokens.ColorInfoContent = normalizeSiteThemeTokenValue(tokens.ColorInfoContent, defaults.ColorInfoContent)
	tokens.ColorSuccess = normalizeSiteThemeTokenValue(tokens.ColorSuccess, defaults.ColorSuccess)
	tokens.ColorSuccessContent = normalizeSiteThemeTokenValue(tokens.ColorSuccessContent, defaults.ColorSuccessContent)
	tokens.ColorWarning = normalizeSiteThemeTokenValue(tokens.ColorWarning, defaults.ColorWarning)
	tokens.ColorWarningContent = normalizeSiteThemeTokenValue(tokens.ColorWarningContent, defaults.ColorWarningContent)
	tokens.ColorError = normalizeSiteThemeTokenValue(tokens.ColorError, defaults.ColorError)
	tokens.ColorErrorContent = normalizeSiteThemeTokenValue(tokens.ColorErrorContent, defaults.ColorErrorContent)
	tokens.RadiusSelector = normalizeSiteThemeTokenValue(tokens.RadiusSelector, defaults.RadiusSelector)
	tokens.RadiusField = normalizeLegacyRadiusField(normalizeSiteThemeTokenValue(tokens.RadiusField, defaults.RadiusField))
	tokens.RadiusBox = normalizeSiteThemeTokenValue(tokens.RadiusBox, defaults.RadiusBox)
	tokens.SizeSelector = normalizeSiteThemeTokenValue(tokens.SizeSelector, defaults.SizeSelector)
	tokens.SizeField = normalizeSiteThemeTokenValue(tokens.SizeField, defaults.SizeField)
	tokens.Border = normalizeSiteThemeTokenValue(tokens.Border, defaults.Border)
	tokens.Depth = normalizeSiteThemeTokenValue(tokens.Depth, defaults.Depth)
}

func (tokens SiteThemeTokens) BaseColor() string {
	return sanitizeSiteThemeTokenValue(tokens.ColorBase100)
}

func (tokens SiteThemeTokens) AppendCSSVariables(sb *strings.Builder) {
	appendSiteThemeCSSVar(sb, "color-base-100", tokens.ColorBase100)
	appendSiteThemeCSSVar(sb, "color-base-200", tokens.ColorBase200)
	appendSiteThemeCSSVar(sb, "color-base-300", tokens.ColorBase300)
	appendSiteThemeCSSVar(sb, "color-base-content", tokens.ColorBaseContent)
	appendSiteThemeCSSVar(sb, "color-icon-muted", tokens.ColorIconMuted)
	appendSiteThemeCSSVar(sb, "color-line", tokens.ColorLine)
	appendSiteThemeCSSVar(sb, "color-primary", tokens.ColorPrimary)
	appendSiteThemeCSSVar(sb, "color-primary-content", tokens.ColorPrimaryContent)
	appendSiteThemeCSSVar(sb, "color-secondary", tokens.ColorSecondary)
	appendSiteThemeCSSVar(sb, "color-secondary-content", tokens.ColorSecondaryContent)
	appendSiteThemeCSSVar(sb, "color-accent", tokens.ColorAccent)
	appendSiteThemeCSSVar(sb, "color-accent-content", tokens.ColorAccentContent)
	appendSiteThemeCSSVar(sb, "color-neutral", tokens.ColorNeutral)
	appendSiteThemeCSSVar(sb, "color-neutral-content", tokens.ColorNeutralContent)
	appendSiteThemeCSSVar(sb, "color-info", tokens.ColorInfo)
	appendSiteThemeCSSVar(sb, "color-info-content", tokens.ColorInfoContent)
	appendSiteThemeCSSVar(sb, "color-success", tokens.ColorSuccess)
	appendSiteThemeCSSVar(sb, "color-success-content", tokens.ColorSuccessContent)
	appendSiteThemeCSSVar(sb, "color-warning", tokens.ColorWarning)
	appendSiteThemeCSSVar(sb, "color-warning-content", tokens.ColorWarningContent)
	appendSiteThemeCSSVar(sb, "color-error", tokens.ColorError)
	appendSiteThemeCSSVar(sb, "color-error-content", tokens.ColorErrorContent)
	appendSiteThemeCSSVar(sb, "radius-selector", tokens.RadiusSelector)
	appendSiteThemeCSSVar(sb, "radius-field", tokens.RadiusField)
	appendSiteThemeCSSVar(sb, "radius-box", tokens.RadiusBox)
	appendSiteThemeCSSVar(sb, "size-selector", tokens.SizeSelector)
	appendSiteThemeCSSVar(sb, "size-field", tokens.SizeField)
	appendSiteThemeCSSVar(sb, "border", tokens.Border)
	appendSiteThemeCSSVar(sb, "depth", tokens.Depth)
}

func normalizeSiteThemeTokenValue(value string, defaultValue string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "{};<>") {
		return defaultValue
	}
	return value
}

func normalizeLegacyRadiusField(value string) string {
	switch strings.TrimSpace(value) {
	case "0.375rem", "6px":
		return "0.5rem"
	default:
		return value
	}
}

func sanitizeSiteThemeTokenValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "{};<>") {
		return ""
	}
	return value
}

func appendSiteThemeCSSVar(sb *strings.Builder, name string, value string) {
	value = sanitizeSiteThemeTokenValue(value)
	if value == "" {
		return
	}
	sb.WriteString("--gf-")
	sb.WriteString(name)
	sb.WriteByte(':')
	sb.WriteString(value)
	sb.WriteByte(';')
}

type SiteThemeDefinition struct {
	Name        string          `json:"name"`
	Label       string          `json:"label"`
	ColorScheme string          `json:"colorScheme"`
	Tokens      SiteThemeTokens `json:"tokens"`
}

type SiteThemePrepublish struct {
	Enabled   bool                  `json:"enabled"`
	Themes    []SiteThemeDefinition `json:"themes"`
	UpdatedAt string                `json:"updatedAt,omitempty"`
}

func FirstSiteThemeDefinition(themes []SiteThemeDefinition) SiteThemeDefinition {
	if len(themes) == 0 {
		return SiteThemeDefinition{}
	}
	return themes[0]
}

func NormalizeSiteThemeDefinitions(themes []SiteThemeDefinition, defaults []SiteThemeDefinition, fallback SiteThemeDefinition) []SiteThemeDefinition {
	if len(themes) == 0 {
		return cloneSiteThemeDefinitions(defaults)
	}
	for index := range themes {
		NormalizeSiteThemeDefinition(&themes[index], defaults, fallback)
	}
	return themes
}

func NormalizeSiteThemeDefinition(theme *SiteThemeDefinition, defaults []SiteThemeDefinition, fallback SiteThemeDefinition) {
	defaultTheme := defaultSiteThemeDefinition(theme.Name, defaults, fallback)
	if theme.Name != defaultTheme.Name {
		theme.Name = defaultTheme.Name
	}
	if theme.Label == "" {
		theme.Label = defaultTheme.Label
	}
	if !isSiteThemeColorScheme(theme.ColorScheme) {
		theme.ColorScheme = defaultTheme.ColorScheme
	}
	theme.Tokens.NormalizeFrom(defaultTheme.Tokens)
}

func cloneSiteThemeDefinitions(themes []SiteThemeDefinition) []SiteThemeDefinition {
	cloned := make([]SiteThemeDefinition, len(themes))
	copy(cloned, themes)
	return cloned
}

func defaultSiteThemeDefinition(name string, defaults []SiteThemeDefinition, fallback SiteThemeDefinition) SiteThemeDefinition {
	name = strings.TrimSpace(name)
	for _, theme := range defaults {
		if theme.Name == name {
			return theme
		}
	}
	return fallback
}

func isSiteThemeColorScheme(value string) bool {
	return value == "dark" || value == "light"
}
