package themeservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"net/url"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

const (
	LightName = "gf-light"
	DarkName  = "gf-dark"
)

type RuntimeTheme struct {
	Enabled bool
	Colors  RuntimeThemeColors
	CSS     string
	ETag    string
	Href    string
}

type RuntimeThemeColors struct {
	Light string
	Dark  string
}

func (colors RuntimeThemeColors) Payload() map[string]string {
	if colors.Light == "" && colors.Dark == "" {
		return nil
	}
	payload := make(map[string]string, 2)
	if colors.Light != "" {
		payload[LightName] = colors.Light
	}
	if colors.Dark != "" {
		payload[DarkName] = colors.Dark
	}
	return payload
}

var runtimeTheme atomic.Pointer[RuntimeTheme]

func init() {
	hotdataserve.OnPageConfigChange(func(context.Context) error {
		v := BuildRuntime(hotdataserve.GetSiteThemeConfigCache())
		runtimeTheme.Store(&v)
		return nil
	}, pageConfig.SiteTheme)
}
func Defaults() pageConfig.SiteThemeConfig {
	return NormalizeConfig(defaultconfig.GetDefaultSiteThemeConfig())
}

func LoadConfig() pageConfig.SiteThemeConfig {
	return NormalizeConfig(hotdataserve.GetSiteThemeConfigCache())
}

func Runtime() RuntimeTheme {
	if value := runtimeTheme.Load(); value != nil {
		return *value
	}
	value := BuildRuntime(hotdataserve.GetSiteThemeConfigCache())
	runtimeTheme.CompareAndSwap(nil, &value)
	return *runtimeTheme.Load()
}
func ClearCaches() { hotdataserve.ClearSiteThemeConfigCache() }
func BuildRuntime(rawConfig pageConfig.SiteThemeConfig) RuntimeTheme {
	config := NormalizeConfig(rawConfig)
	css := BuildCSS(config)
	colors := themeColors(config)
	hash := ""
	etag := ""
	if css != "" {
		sum := sha256.Sum256([]byte(css))
		hash = hex.EncodeToString(sum[:8])
		etag = `"` + hash + `"`
	}
	href := ""
	if config.Enabled && css != "" {
		href = "/site-theme.css?v=" + url.QueryEscape(hash)
	}
	return RuntimeTheme{
		Enabled: config.Enabled,
		Colors:  colors,
		CSS:     css,
		ETag:    etag,
		Href:    href,
	}
}

func NormalizeConfig(config pageConfig.SiteThemeConfig) pageConfig.SiteThemeConfig {
	config = CloneConfig(config)
	defaultConfig := defaultconfig.GetDefaultSiteThemeConfig()
	fallbackTheme := pageConfig.FirstSiteThemeDefinition(defaultConfig.Themes)
	config.Themes = pageConfig.NormalizeSiteThemeDefinitions(config.Themes, defaultConfig.Themes, fallbackTheme)
	config.Prepublish = NormalizePrepublish(config.Prepublish, defaultConfig.Themes, fallbackTheme)
	if config.Version == 2 {
		// Only restore the complete v2 Goose palette. Keep custom colors intact.
		legacy := CloneDefinitions(defaultConfig.Themes)
		for i := range legacy {
			if legacy[i].Name == LightName {
				legacy[i].Tokens.ColorLine = "#d1d8e2"
			}
		}
		if slices.Equal(config.Themes, legacy) {
			config.Themes = CloneDefinitions(defaultConfig.Themes)
		}
		if config.Prepublish != nil && slices.Equal(config.Prepublish.Themes, legacy) {
			config.Prepublish.Themes = CloneDefinitions(defaultConfig.Themes)
		}
	}
	if config.Version < 3 {
		config.Version = defaultConfig.Version
	}
	return config
}

func CloneDefinitions(themes []pageConfig.SiteThemeDefinition) []pageConfig.SiteThemeDefinition {
	cloned := make([]pageConfig.SiteThemeDefinition, len(themes))
	copy(cloned, themes)
	return cloned
}

func NormalizePrepublish(prepublish *pageConfig.SiteThemePrepublish, defaults []pageConfig.SiteThemeDefinition, fallback pageConfig.SiteThemeDefinition) *pageConfig.SiteThemePrepublish {
	if prepublish == nil || len(prepublish.Themes) == 0 {
		return nil
	}
	prepublish = ClonePrepublish(prepublish)
	prepublish.Themes = pageConfig.NormalizeSiteThemeDefinitions(prepublish.Themes, defaults, fallback)
	return prepublish
}

func ClonePrepublish(prepublish *pageConfig.SiteThemePrepublish) *pageConfig.SiteThemePrepublish {
	if prepublish == nil {
		return nil
	}
	cloned := *prepublish
	cloned.Themes = CloneDefinitions(prepublish.Themes)
	return &cloned
}

func CloneConfig(config pageConfig.SiteThemeConfig) pageConfig.SiteThemeConfig {
	config.Themes = CloneDefinitions(config.Themes)
	config.Prepublish = ClonePrepublish(config.Prepublish)
	return config
}

func BuildCSS(config pageConfig.SiteThemeConfig) string {
	if !config.Enabled {
		return ""
	}

	var sb strings.Builder
	for _, theme := range config.Themes {
		name := sanitizeThemeName(theme.Name)
		if name == "" {
			continue
		}
		sb.WriteString(`[data-theme="`)
		sb.WriteString(name)
		sb.WriteString(`"]{`)
		if theme.ColorScheme == "dark" || theme.ColorScheme == "light" {
			sb.WriteString("color-scheme:")
			sb.WriteString(theme.ColorScheme)
			sb.WriteByte(';')
		}
		theme.Tokens.AppendCSSVariables(&sb)
		sb.WriteString("}\n")
	}
	return sb.String()
}

func themeColors(config pageConfig.SiteThemeConfig) RuntimeThemeColors {
	var colors RuntimeThemeColors
	if !config.Enabled {
		return colors
	}
	for _, theme := range config.Themes {
		name := sanitizeThemeName(theme.Name)
		if name == "" {
			continue
		}
		color := theme.Tokens.BaseColor()
		if color == "" {
			continue
		}
		switch name {
		case LightName:
			colors.Light = color
		case DarkName:
			colors.Dark = color
		}
	}
	return colors
}

func sanitizeThemeName(value string) string {
	value = strings.TrimSpace(value)
	if value != LightName && value != DarkName {
		return ""
	}
	return value
}
