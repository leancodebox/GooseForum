package page

import "github.com/leancodebox/GooseForum/app/models/forum/pageConfig"

type ManageHomeProps struct{}

type ThemePreviewProps struct {
	Theme    pageConfig.SiteThemeConfig `json:"theme"`
	Defaults pageConfig.SiteThemeConfig `json:"defaults"`
}
