package api

import (
	"errors"
	"net/http"

	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/oauthservice"
)

func GetOAuthSettings(req component.BetterRequest[component.Null]) component.Response {
	return component.SuccessResponse(oauthservice.AdminSettings())
}

type SaveOAuthSettingsReq struct {
	Settings *oauthservice.SettingsUpdate `json:"settings" binding:"required"`
}

func SaveOAuthSettings(req component.BetterRequest[SaveOAuthSettingsReq]) component.Response {
	if err := oauthservice.SaveSettings(*req.Params.Settings); err != nil {
		if errors.Is(err, configbroadcast.ErrPublish) || errors.Is(err, configbroadcast.ErrRefresh) {
			return configSaveResult(err)
		}
		return component.BuildResponse(http.StatusOK, component.ResultStruct{Code: component.FAIL, Message: err.Error()})
	}
	return component.SuccessResponse(oauthservice.AdminSettings())
}
