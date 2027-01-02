package hotdataserve

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

type pageSnapshot struct {
	derived                         sync.Map
	agreements                      pageConfig.AgreementsConfig
	site                            pageConfig.SiteSettingsConfig
	chrome                          pageConfig.SiteChromeConfig
	theme                           pageConfig.SiteThemeConfig
	mail                            pageConfig.MailSettingsConfig
	posting                         pageConfig.PostingContent
	security                        pageConfig.SecurityAndRegistration
	trust                           pageConfig.TrustConfig
	agent                           pageConfig.AgentSettingsConfig
	sensitive                       pageConfig.SensitiveWordConfig
	oauth                           pageConfig.OAuthSettingsConfig
	oidc                            pageConfig.OIDCProviderSettingsConfig
	notify                          pageConfig.HttpNotifyConfig
	seo                             pageConfig.SEOConfig
	securityErr, trustErr, agentErr error
	sensitiveErr                    error
	inputs                          map[string]string
	linkCount                       int
	announcement                    pageConfig.AnnouncementConfig
	sponsors                        pageConfig.SponsorsConfig
	links                           []pageConfig.FriendLinksGroup
}

var pages atomic.Pointer[pageSnapshot]
var pageChanges = configbroadcast.New("pageConfig.changed", reloadPageConfigs)

func StartPageConfigs(ctx context.Context) error { return pageChanges.Start(ctx, errApplyRuntime) }

func PageConfigsChanged(ctx context.Context) error { return pageChanges.Changed(ctx) }

func defaultPages() pageSnapshot {
	return pageSnapshot{
		site:         defaultconfig.GetDefaultSiteSettingsConfig(),
		theme:        defaultconfig.GetDefaultSiteThemeConfig(),
		chrome:       defaultconfig.GetDefaultSiteChromeConfig(),
		mail:         defaultconfig.GetDefaultEmailSettingsConfig(),
		posting:      defaultconfig.GetDefaultPostingSettingsConfig(),
		security:     defaultconfig.GetDefaultSecuritySettingsConfig(),
		trust:        pageConfig.DefaultTrustSettings(),
		agent:        pageConfig.DefaultAgentSettings(),
		sensitive:    defaultconfig.GetDefaultSensitiveWordConfig(),
		oauth:        defaultconfig.GetDefaultOAuthSettingsConfig(),
		notify:       defaultconfig.GetDefaultHttpNotifyConfig(),
		inputs:       make(map[string]string),
		announcement: defaultconfig.GetDefaultAnnouncementConfig(),
		sponsors:     defaultconfig.GetDefaultSponsorsConfig(),
		links:        defaultconfig.GetDefaultFriendLinksConfig(),
	}
}

// Registered by the owning services during package initialization. Only the serialized
// refresh path mutates pending, including retries after a runtime rebuild fails.
type pageEffect struct {
	keys    []string
	apply   func(context.Context) error
	pending bool
}

// SiteURL selects the authentication dependency within the broader site settings.
const SiteURL = "siteSettings.siteUrl"

var effects []*pageEffect
var errApplyRuntime = errors.New("apply page configuration runtime")

func OnPageConfigChange(apply func(context.Context) error, keys ...string) {
	effects = append(effects, &pageEffect{apply: apply, keys: keys, pending: true})
}

var snapshotMu sync.Mutex

func reloadPageConfigs(ctx context.Context) error {
	previous, next, err := loadPageSnapshot(ctx, false)
	if err != nil {
		return err
	}
	var applyErr error
	for _, effect := range effects {
		for _, key := range effect.keys {
			if previous == nil || inputChanged(key, previous, next) {
				effect.pending = true
				break
			}
		}
		if effect.pending {
			err := effect.apply(ctx)
			effect.pending = err != nil
			if err != nil {
				slog.Error("apply page configuration", "settings", effect.keys, "err", err)
				applyErr = errors.Join(applyErr, err)
			}
		}
	}
	if applyErr != nil {
		return errors.Join(errApplyRuntime, applyErr)
	}
	return nil
}

func inputChanged(key string, previous, next *pageSnapshot) bool {
	if key == SiteURL {
		return previous.site.SiteUrl != next.site.SiteUrl
	}
	before, had := previous.inputs[key]
	after, has := next.inputs[key]
	return had != has || before != after
}

func loadPageSnapshot(ctx context.Context, onlyIfMissing bool) (*pageSnapshot, *pageSnapshot, error) {
	snapshotMu.Lock()
	defer snapshotMu.Unlock()
	previous := pages.Load()
	if onlyIfMissing && previous != nil {
		return previous, previous, nil
	}
	rows, err := pageConfig.SnapshotRows(ctx)
	if err != nil {
		return previous, nil, err
	}
	next := defaultPages()
	fallback := previous
	if fallback == nil {
		fallback = &next
	}
	for _, row := range rows {
		next.inputs[row.PageType] = row.Config
		switch row.PageType {
		case pageConfig.RegistrationAgreements:
			next.agreements = decodePage(row, fallback.agreements)
		case pageConfig.SiteSettings:
			next.site = decodePage(row, fallback.site)
		case pageConfig.SiteChrome:
			next.chrome = decodePage(row, fallback.chrome)
		case pageConfig.SiteTheme:
			next.theme = decodePage(row, fallback.theme)
		case pageConfig.EmailSettings:
			next.mail = decodePage(row, fallback.mail)
		case pageConfig.PostingSettings:
			next.posting = decodePage(row, fallback.posting)
		case pageConfig.OAuthSettings:
			next.oauth = decodePage(row, pageConfig.OAuthSettingsConfig{})
		case pageConfig.OIDCProvider:
			next.oidc = decodePage(row, pageConfig.OIDCProviderSettingsConfig{})
		case pageConfig.SensitiveWordSettings:
			var config *pageConfig.SensitiveWordConfig
			config, next.sensitiveErr = jsonopt.DecodeE[*pageConfig.SensitiveWordConfig](row.Config)
			if next.sensitiveErr == nil {
				if config == nil {
					next.sensitiveErr = errors.New("empty moderation settings")
				} else {
					next.sensitive = *config
				}
			}
		case pageConfig.SEO:
			next.seo = decodePage(row, pageConfig.SEOConfig{})
		case pageConfig.HttpNotify:
			next.notify = decodePage(row, pageConfig.HttpNotifyConfig{})
		case pageConfig.SecuritySettings:
			next.security, next.securityErr = pageConfig.DecodeSecuritySettings(row.Config, next.security)
		case pageConfig.AgentSettings:
			next.agent, next.agentErr = pageConfig.DecodeAgentSettings(row.Config)
		case pageConfig.TrustSettings:
			next.trust, next.trustErr = pageConfig.DecodeTrustSettings([]byte(row.Config))

		case pageConfig.Announcement:
			next.announcement = decodePage(row, fallback.announcement)
		case pageConfig.SponsorsPage:
			next.sponsors = decodePage(row, fallback.sponsors)
		case pageConfig.FriendShipLinks:
			next.links = decodePage(row, fallback.links)
		}
	}

	next.prepare()
	pages.Store(&next)
	return previous, &next, nil
}

// The caller selects either the last usable value or a disabled configuration.
func decodePage[T any](row pageConfig.Entity, fallback T) T {
	value, err := jsonopt.DecodeE[T](row.Config)
	if err != nil {
		slog.Warn("invalid page configuration", "page_type", row.PageType, "err", err)
		return fallback
	}
	return value
}

func (p *pageSnapshot) prepare() {
	if p.site.MaxConcurrentEventPolls < 1 {
		p.site.MaxConcurrentEventPolls = pageConfig.DefaultMaxConcurrentEventPolls
	}
	for _, group := range p.links {
		p.linkCount += len(group.Links)
	}
	p.announcement.PrepareHTML()
}

func currentPageConfigs() *pageSnapshot {
	if p := pages.Load(); p != nil {
		return p
	}
	// Callers outside serve may read before server startup.
	if _, _, err := loadPageSnapshot(context.Background(), true); err != nil {
		slog.Error("load page configuration", "err", err)
		fallback := defaultPages()
		fallback.securityErr, fallback.trustErr, fallback.agentErr = err, err, err
		fallback.sensitiveErr = err
		fallback.prepare()
		return &fallback
	}
	return pages.Load()
}

// CheckCredentialRevision validates saved credentials before each outbound
// attempt. Unsaved probes have no revision. Local pools are fenced on reload.
func CheckCredentialRevision(ctx context.Context, key string, revision uint64) error {
	if revision == 0 || sharedcache.SingleInstance() {
		return nil
	}
	return pageConfig.CheckRevision(ctx, key, revision)
}

// RawPageConfig reads a stored page type, including types without a typed getter.
func RawPageConfig(pageType string) (string, bool) {
	return currentPageConfigs().raw(pageType)
}

func (p *pageSnapshot) raw(pageType string) (string, bool) {
	value, found := p.inputs[pageType]
	return value, found
}

// PageConfigReader decodes service-owned settings once per immutable snapshot.
// The decoder can read multiple keys from the same snapshot for legacy settings.
func PageConfigReader[T any](decode func(get func(string) (string, bool)) (T, string, error)) func() (T, string, error) {
	type entry struct {
		once  sync.Once
		value T
		raw   string
		err   error
	}
	key := new(byte)
	return func() (T, string, error) {
		page := currentPageConfigs()
		v, ok := page.derived.Load(key)
		if !ok {
			v, _ = page.derived.LoadOrStore(key, &entry{})
		}
		item := v.(*entry)
		item.once.Do(func() { item.value, item.raw, item.err = decode(page.raw) })
		return item.value, item.raw, item.err
	}
}

func RegistrationAgreement(kind, locale string) (pageConfig.Agreement, string) {
	snapshot := currentPageConfigs()
	return snapshot.agreements.AgreementFor(kind, locale, snapshot.site.DefaultLocale)
}
func EditableRegistrationAgreements() map[string]pageConfig.AgreementPair {
	return currentPageConfigs().agreements.EditableAgreements()
}

func SponsorsConfigCache() pageConfig.SponsorsConfig {
	return pageConfig.CloneSponsorsConfig(currentPageConfigs().sponsors)
}

func GetFriendLinksConfigCache() []pageConfig.FriendLinksGroup {
	return pageConfig.CloneFriendLinks(currentPageConfigs().links)
}

func GetAnnouncementConfigCache() pageConfig.AnnouncementConfig {
	value := currentPageConfigs().announcement
	value.Items = slices.Clone(value.Items)
	return value
}
