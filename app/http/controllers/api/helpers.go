package api

import (
	"context"
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func dataMap(key string, value any) component.DataMap {
	return component.DataMap{key: value}
}

func successDataMap(key string, value any) component.Response {
	return component.SuccessResponse(dataMap(key, value))
}

func savePageConfig(pageType string, config any) component.Response {
	if err := pageConfig.SaveConfig(pageType, jsonopt.Encode(config)); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return pageConfigSaved()
}

func pageConfigSaved() component.Response {
	return configSaveResult(hotdataserve.PageConfigsChanged(context.Background()))
}
func configSaveResult(err error) component.Response {
	if err != nil {
		if errors.Is(err, configbroadcast.ErrRefresh) {
			return component.FailResponseCode(component.MessageConfigRefreshFailed, nil)
		}
		if errors.Is(err, configbroadcast.ErrPublish) {
			return component.FailResponseCode(component.MessageConfigPublishFailed, nil)
		}
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponseCode("success", component.MessageOperationSuccess, nil)
}
