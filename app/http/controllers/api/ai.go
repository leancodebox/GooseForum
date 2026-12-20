package api

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/aiservice"
	"github.com/leancodebox/GooseForum/app/service/topicsummaryservice"
)

func aiResponse(v any, err error) component.Response {
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, component.MessageParams{"code": err.Error()})
	}
	return component.SuccessResponse(v)
}
func GetAISettings(req component.BetterRequest[component.Null]) component.Response {
	req.GinContext.Header("Cache-Control", "no-store")
	return aiResponse(aiservice.Settings())
}

type SaveAISettingsReq struct {
	Settings *aiservice.Config `json:"settings" binding:"required"`
}

func SaveAISettings(req component.BetterRequest[SaveAISettingsReq]) component.Response {
	if err := topicsummaryservice.ValidateModelChange(*req.Params.Settings); err != nil {
		return aiResponse(nil, err)
	}
	if err := aiservice.Save(*req.Params.Settings); err != nil {
		return aiResponse(nil, err)
	}
	return pageConfigSaved()
}
func ListAIModels(req component.BetterRequest[aiservice.Probe]) component.Response {
	return aiResponse(req.Params.Run(req.GinContext.Request.Context(), true))
}
func TestAIModel(req component.BetterRequest[aiservice.Probe]) component.Response {
	return aiResponse(req.Params.Run(req.GinContext.Request.Context(), false))
}

func GetTopicSummarySettings(req component.BetterRequest[component.Null]) component.Response {
	req.GinContext.Header("Cache-Control", "no-store")
	return aiResponse(topicsummaryservice.Settings())
}

type TopicSummaryRequest struct {
	Settings *topicsummaryservice.Config `json:"settings" binding:"required"`
	Content  string                      `json:"content"`
}

func SaveTopicSummarySettings(req component.BetterRequest[TopicSummaryRequest]) component.Response {
	if err := topicsummaryservice.Save(*req.Params.Settings); err != nil {
		return aiResponse(nil, err)
	}
	return pageConfigSaved()
}
func PreviewTopicSummary(req component.BetterRequest[TopicSummaryRequest]) component.Response {
	req.GinContext.Header("Cache-Control", "no-store")
	return aiResponse(topicsummaryservice.Preview(req.GinContext.Request.Context(), *req.Params.Settings, req.Params.Content))
}
