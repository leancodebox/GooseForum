package api

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/avatarframes"
	"github.com/leancodebox/GooseForum/app/service/frameservice"
)

func frameResponse(data any, err error) component.Response {
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(data)
}

type FrameIDs struct {
	IDs []uint64 `json:"ids"`
}

func FrameDisplays(req component.BetterRequest[FrameIDs]) component.Response {
	if len(req.Params.IDs) == 0 || len(req.Params.IDs) > 100 {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return frameResponse(avatarframes.Displays(req.Params.IDs))
}
func MyFrames(req component.BetterRequest[component.Null]) component.Response {
	return frameResponse(frameservice.Mine(req.UserId))
}

type FrameSelection struct {
	ID *uint64 `json:"id"`
}

func WearFrame(req component.BetterRequest[FrameSelection]) component.Response {
	if req.Params.ID == nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return frameResponse(nil, avatarframes.Wear(req.UserId, *req.Params.ID))
}
func FrameList(req component.BetterRequest[component.Null]) component.Response {
	return frameResponse(avatarframes.List())
}
func FrameSave(req component.BetterRequest[avatarframes.Frame]) component.Response {
	return frameResponse(nil, frameservice.Save(req.Params))
}
func FrameGrant(req component.BetterRequest[frameservice.Change]) component.Response {
	return frameResponse(nil, frameservice.Apply(req.UserId, req.Params))
}

type FramePage struct {
	Code   string `json:"code"`
	Before uint64 `json:"before"`
}

func FrameHistory(req component.BetterRequest[FramePage]) component.Response {
	return frameResponse(avatarframes.History(req.Params.Code, req.Params.Before))
}
