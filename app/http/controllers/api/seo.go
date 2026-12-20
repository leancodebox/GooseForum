package api

import (
	"crypto/rand"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/indexnow"
)

func GetSEOSettings(_ component.BetterRequest[component.Null]) component.Response {
	site, status := indexnow.SiteURL()
	return component.SuccessResponse(map[string]any{
		"siteUrl":    site,
		"siteStatus": status,
		"enabled":    hotdataserve.GetSEOConfigCache().IndexNow.Enabled,
		"last":       indexnow.Last(site),
	})
}

type SaveSEOSettingsReq struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

func SaveSEOSettings(req component.BetterRequest[SaveSEOSettingsReq]) component.Response {
	cfg := hotdataserve.GetSEOConfigCache()
	cfg.IndexNow.Enabled = *req.Params.Enabled
	if cfg.IndexNow.Enabled {
		if site, _ := indexnow.SiteURL(); site == "" {
			return component.FailResponseCode(component.MessageOperationFailed, nil)
		}
		if cfg.IndexNow.Key == "" {
			cfg.IndexNow.Key = rand.Text()
		}
	}
	return savePageConfig(pageConfig.SEO, cfg)
}

func TestIndexNow(_ component.BetterRequest[component.Null]) component.Response {
	r := indexnow.Test()
	if r == nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(r)
}
