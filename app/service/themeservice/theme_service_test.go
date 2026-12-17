package themeservice

import (
	"reflect"
	"testing"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

func TestNormalizeConfigDoesNotMutateInput(t *testing.T) {
	input := pageConfig.SiteThemeConfig{
		Enabled: true,
		Themes: []pageConfig.SiteThemeDefinition{
			{
				Name:        LightName,
				ColorScheme: "light",
				Tokens: pageConfig.SiteThemeTokens{
					ColorBase100: "oklch(100% 0 0)",
					RadiusField:  "6px",
				},
			},
		},
		Prepublish: &pageConfig.SiteThemePrepublish{
			Enabled: true,
			Themes: []pageConfig.SiteThemeDefinition{
				{
					Name:        DarkName,
					ColorScheme: "dark",
					Tokens: pageConfig.SiteThemeTokens{
						ColorBase100: "oklch(20% 0 0)",
					},
				},
			},
		},
	}
	original := CloneConfig(input)

	normalized := NormalizeConfig(input)

	if !reflect.DeepEqual(input, original) {
		t.Fatal("NormalizeConfig should not mutate the input config")
	}
	if normalized.Themes[0].Tokens.RadiusField != "0.5rem" {
		t.Fatalf("expected radius-field legacy value to be normalized, got %q", normalized.Themes[0].Tokens.RadiusField)
	}
}

func TestNormalizeConfigIgnoresInvalidPrepublish(t *testing.T) {
	normalized := NormalizeConfig(pageConfig.SiteThemeConfig{
		Enabled: true,
		Prepublish: &pageConfig.SiteThemePrepublish{
			Enabled: true,
		},
	})

	if normalized.Prepublish != nil {
		t.Fatal("expected empty prepublish themes to be treated as missing")
	}
}

func TestDefaultLightThemeMatchesBrowserThemeColor(t *testing.T) {
	for _, theme := range Defaults().Themes {
		if theme.Name == LightName {
			if color := theme.Tokens.BaseColor(); color != "#fbfdff" {
				t.Fatalf("expected default light base color #fbfdff, got %q", color)
			}
			return
		}
	}
	t.Fatal("default light theme is missing")
}

func TestNormalizeLegacyGooseBorders(t *testing.T) {
	config := Defaults()
	config.Version = 2
	config.Themes[0].Tokens.ColorLine = "#d1d8e2"
	config.Prepublish = &pageConfig.SiteThemePrepublish{Themes: CloneDefinitions(config.Themes)}
	got := NormalizeConfig(config)
	if got.Version != 3 || got.Themes[0].Tokens.ColorLine != "#e2e8f0" || got.Prepublish.Themes[0].Tokens.ColorLine != "#e2e8f0" {
		t.Fatal("legacy Goose borders should follow the new default in preview and published themes")
	}
	config.Prepublish.Themes[0].Tokens.ColorPrimary = "#abcdef"
	config.Themes[0].Tokens.ColorLine = "#123456"
	custom := NormalizeConfig(config)
	if !reflect.DeepEqual(custom.Themes, config.Themes) || !reflect.DeepEqual(custom.Prepublish, config.Prepublish) {
		t.Fatal("custom themes must keep their colors")
	}
	got.Themes[0].Tokens.ColorLine = "#d1d8e2"
	if NormalizeConfig(got).Themes[0].Tokens.ColorLine != "#d1d8e2" {
		t.Fatal("v3 themes can explicitly select the darker border")
	}
}
