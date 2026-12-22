package hotdataserve

import (
	"context"
	"log/slog"
	"slices"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

func MaxConcurrentEventPolls() int { return currentPageConfigs().site.MaxConcurrentEventPolls }

func GetSiteSettingsConfigCache() pageConfig.SiteSettingsConfig {
	v := currentPageConfigs().site
	if v.SiteIcon != nil {
		icon := *v.SiteIcon
		v.SiteIcon = &icon
	}
	v.AvatarPool = slices.Clone(v.AvatarPool)
	return v
}

func GetSiteThemeConfigCache() pageConfig.SiteThemeConfig {
	v := currentPageConfigs().theme
	v.Themes = slices.Clone(v.Themes)
	if v.Prepublish != nil {
		p := *v.Prepublish
		p.Themes = slices.Clone(p.Themes)
		v.Prepublish = &p
	}
	return v
}

func GetSiteChromeConfigCache() pageConfig.SiteChromeConfig {
	v := currentPageConfigs().chrome
	v.Header = slices.Clone(v.Header)
	v.MainMenu = slices.Clone(v.MainMenu)
	v.Resources = slices.Clone(v.Resources)
	v.HiddenSidebarSystemLinks = slices.Clone(v.HiddenSidebarSystemLinks)
	v.SidebarGroups = slices.Clone(v.SidebarGroups)
	for i := range v.SidebarGroups {
		v.SidebarGroups[i].Items = slices.Clone(v.SidebarGroups[i].Items)
	}
	v.FooterInfo.Primary = slices.Clone(v.FooterInfo.Primary)
	v.FooterInfo.List = slices.Clone(v.FooterInfo.List)
	return v
}

func GetMailSettingsConfigCache() pageConfig.MailSettingsConfig { return currentPageConfigs().mail }

func LoadSecuritySettings() (pageConfig.SecurityAndRegistration, error) {
	p := currentPageConfigs()
	v := p.security
	v.AllowedDomains = slices.Clone(v.AllowedDomains)
	v.RegistrationCaptcha = clonePtr(v.RegistrationCaptcha)
	if v.RegistrationCaptcha != nil {
		v.RegistrationCaptcha.ScoreThreshold = clonePtr(v.RegistrationCaptcha.ScoreThreshold)
	}
	return v, p.securityErr
}

func GetSecuritySettingsConfigCache() pageConfig.SecurityAndRegistration {
	v, err := LoadSecuritySettings()
	if err != nil {
		slog.Error("load security settings", "err", err)
		return pageConfig.SecurityAndRegistration{EnableEmailVerification: true}
	}
	return v
}

func GetOneboxLimits() pageConfig.OneboxLimits {
	return currentPageConfigs().posting.Onebox.EffectiveLimits()
}

func GetPostingSettingsConfigCache() pageConfig.PostingContent {
	v := currentPageConfigs().posting
	v.Onebox.Domains = slices.Clone(v.Onebox.Domains)
	v.Onebox.BlockedDomains = slices.Clone(v.Onebox.BlockedDomains)
	if v.Onebox.Limits != nil {
		limits := *v.Onebox.Limits
		v.Onebox.Limits = &limits
	}
	v.Attachments.Extensions = slices.Clone(v.Attachments.Extensions)
	v.ExternalLinks.Whitelist = slices.Clone(v.ExternalLinks.Whitelist)
	v.UploadControl.AuthorizedExtensions = slices.Clone(v.UploadControl.AuthorizedExtensions)
	return v
}

func GetSEOConfigCache() pageConfig.SEOConfig { return currentPageConfigs().seo }

func GetHttpNotifyConfigCache() pageConfig.HttpNotifyConfig {
	v := currentPageConfigs().notify
	v.Endpoints = slices.Clone(v.Endpoints)
	for i := range v.Endpoints {
		v.Endpoints[i].Events = slices.Clone(v.Endpoints[i].Events)
	}
	return v
}

func GetOAuthSettingsConfigCache() pageConfig.OAuthSettingsConfig {
	v := currentPageConfigs().oauth
	v.Custom = slices.Clone(v.Custom)
	for i := range v.Custom {
		v.Custom[i].Scopes = slices.Clone(v.Custom[i].Scopes)
	}
	return v
}

func GetOIDCProviderSettings() pageConfig.OIDCProviderSettingsConfig {
	return currentPageConfigs().oidc
}

func SensitiveWordSettings() (pageConfig.SensitiveWordConfig, error) {
	p := currentPageConfigs()
	return p.sensitive, p.sensitiveErr
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}

func ClearSiteSettingsConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearSiteChromeConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearSiteThemeConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearMailSettingsConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearSecuritySettingsConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearPostingSettingsConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearHttpNotifyConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearOAuthSettingsConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearAgentSettingsConfigCache() { _ = PageConfigsChanged(context.Background()) }

func ClearTrustSettingsCache() { _ = PageConfigsChanged(context.Background()) }
