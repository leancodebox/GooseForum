package hotdataserve

import (
	"context"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

const (
	configFastCacheTTL = 5 * time.Second
	configSlowCacheTTL = time.Minute
	configRareCacheTTL = time.Hour
)

func cachedConfig[V any](cache sharedcache.Cache[V], ttl time.Duration, load func(context.Context) (V, error)) V {
	value, err := cache.GetOrLoad(context.Background(), "", ttl, load)
	if err != nil {
		slog.Error("load page configuration", "err", err)
	}
	return value
}

var sponsorsConfigCache = sharedcache.New[pageConfig.SponsorsConfig]("sponsors-config", cacheconfig.Current().PageConfig)

func SponsorsConfigCache() pageConfig.SponsorsConfig {
	return cachedConfig(sponsorsConfigCache, configSlowCacheTTL, func(context.Context) (pageConfig.SponsorsConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.SponsorsPage, defaultconfig.GetDefaultSponsorsConfig()), nil
	})
}

var siteSettingsConfigCache = sharedcache.New[pageConfig.SiteSettingsConfig]("site-settings-config", cacheconfig.Current().PageConfig)

func GetSiteSettingsConfigCache() pageConfig.SiteSettingsConfig {
	return cachedConfig(siteSettingsConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.SiteSettingsConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.SiteSettings, defaultconfig.GetDefaultSiteSettingsConfig()), nil
	})
}

var siteThemeConfigCache = sharedcache.New[pageConfig.SiteThemeConfig]("site-theme-config", cacheconfig.Current().PageConfig)

func GetSiteThemeConfigCache() pageConfig.SiteThemeConfig {
	return cachedConfig(siteThemeConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.SiteThemeConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.SiteTheme, defaultconfig.GetDefaultSiteThemeConfig()), nil
	})
}

var siteChromeConfigCache = sharedcache.New[pageConfig.SiteChromeConfig]("site-chrome-config", cacheconfig.Current().PageConfig)

func GetSiteChromeConfigCache() pageConfig.SiteChromeConfig {
	return cachedConfig(siteChromeConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.SiteChromeConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.SiteChrome, defaultconfig.GetDefaultSiteChromeConfig()), nil
	})
}

var mailSettingsConfigCache = sharedcache.New[pageConfig.MailSettingsConfig]("mail-settings-config", cacheconfig.Current().PageConfig)

func GetMailSettingsConfigCache() pageConfig.MailSettingsConfig {
	return cachedConfig(mailSettingsConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.MailSettingsConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.EmailSettings, defaultconfig.GetDefaultEmailSettingsConfig()), nil
	})
}

var announcementConfigCache = sharedcache.New[pageConfig.AnnouncementConfig]("announcement-config", cacheconfig.Current().PageConfig)

func GetAnnouncementConfigCache() pageConfig.AnnouncementConfig {
	return cachedConfig(announcementConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.AnnouncementConfig, error) {
		config := pageConfig.GetConfigByPageType(pageConfig.Announcement, defaultconfig.GetDefaultAnnouncementConfig())
		config.PrepareHTML()
		return config, nil
	})
}

var securitySettingsConfigCache = sharedcache.NewFenced[pageConfig.SecurityAndRegistration]("security-settings-config", cacheconfig.Current().PageConfig)

func GetSecuritySettingsConfigCache() pageConfig.SecurityAndRegistration {
	value, err := LoadSecuritySettings()
	if err != nil {
		slog.Error("load security settings", "err", err)
		return pageConfig.SecurityAndRegistration{EnableEmailVerification: true}
	}
	return value
}

func LoadSecuritySettings() (pageConfig.SecurityAndRegistration, error) {
	return securitySettingsConfigCache.GetOrLoad(context.Background(), "", configFastCacheTTL, func(context.Context) (pageConfig.SecurityAndRegistration, error) { return loadSecuritySettings() })
}

func loadSecuritySettings() (pageConfig.SecurityAndRegistration, error) {
	return pageConfig.SecuritySettingsForPolicy(defaultconfig.GetDefaultSecuritySettingsConfig())
}

var postingSettingsConfigCache = sharedcache.New[pageConfig.PostingContent]("posting-settings-config", cacheconfig.Current().PageConfig)

func GetPostingSettingsConfigCache() pageConfig.PostingContent {
	return cachedConfig(postingSettingsConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.PostingContent, error) {
		return pageConfig.GetPostingSettingsConfig(defaultconfig.GetDefaultPostingSettingsConfig()), nil
	})
}

var httpNotifyConfigCache = sharedcache.New[pageConfig.HttpNotifyConfig]("http-notify-config", cacheconfig.Current().PageConfig)

func GetHttpNotifyConfigCache() pageConfig.HttpNotifyConfig {
	return cachedConfig(httpNotifyConfigCache, configRareCacheTTL, func(context.Context) (pageConfig.HttpNotifyConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.HttpNotify, defaultconfig.GetDefaultHttpNotifyConfig()), nil
	})
}

var oauthSettingsConfigCache = sharedcache.NewFenced[pageConfig.OAuthSettingsConfig]("oauth-settings-config", cacheconfig.Current().PageConfig)

func GetOAuthSettingsConfigCache() pageConfig.OAuthSettingsConfig {
	return cachedConfig(oauthSettingsConfigCache, configFastCacheTTL, func(context.Context) (pageConfig.OAuthSettingsConfig, error) {
		return pageConfig.GetConfigByPageType(pageConfig.OAuthSettings, defaultconfig.GetDefaultOAuthSettingsConfig()), nil
	})
}

func ClearSecuritySettingsConfigCache() {
	securitySettingsConfigCache.Clear(context.Background())
}

func ClearPostingSettingsConfigCache() {
	postingSettingsConfigCache.Clear(context.Background())
}

func ClearHttpNotifyConfigCache() {
	httpNotifyConfigCache.Clear(context.Background())
}

func ClearOAuthSettingsConfigCache() {
	oauthSettingsConfigCache.Clear(context.Background())
}

func ClearSiteSettingsConfigCache() {
	siteSettingsConfigCache.Clear(context.Background())
}

func ClearSiteThemeConfigCache() {
	siteThemeConfigCache.Clear(context.Background())
}

func ClearSiteChromeConfigCache() {
	siteChromeConfigCache.Clear(context.Background())
}

func ClearMailSettingsConfigCache() {
	mailSettingsConfigCache.Clear(context.Background())
}

func ClearAnnouncementConfigCache() {
	announcementConfigCache.Clear(context.Background())
}

func ClearSponsorsConfigCache() {
	sponsorsConfigCache.Clear(context.Background())
}

var friendLinksConfigCache = sharedcache.New[[]pageConfig.FriendLinksGroup]("friend-links-config", cacheconfig.Current().PageConfig)

func GetFriendLinksConfigCache() []pageConfig.FriendLinksGroup {
	return cachedConfig(friendLinksConfigCache, configSlowCacheTTL, func(context.Context) ([]pageConfig.FriendLinksGroup, error) {
		return pageConfig.GetConfigByPageType(pageConfig.FriendShipLinks, defaultconfig.GetDefaultFriendLinksConfig()), nil
	})
}

func ClearFriendLinksConfigCache() {
	friendLinksConfigCache.Clear(context.Background())
}
