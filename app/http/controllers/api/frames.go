package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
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
func FrameSave(req component.BetterRequest[frameservice.SaveInput]) component.Response {
	err := frameservice.Save(req.Params)
	if err == frameservice.ErrSVG {
		return component.FailResponseCode(component.MessageUploadInvalidImage, nil)
	}
	return frameResponse(nil, err)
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

func FrameRecipients(req component.BetterRequest[avatarframes.RecipientQuery]) component.Response {
	return frameResponse(avatarframes.Recipients(req.Params))
}

// FrameSVG is an image-only endpoint for site-managed decorations. Never serve the
// XML as an ordinary upload or allow it to run as an active same-origin document.
func FrameSVG(c fiber.Ctx) {
	data, err := avatarframes.SVG(c.Params("code"))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "public, max-age=86400")
	if !c.Request().URI().QueryArgs().Has("motion") {
		data = frameservice.StillSVG(data)
	}
	c.Set("Content-Type", "image/svg+xml; charset=utf-8")
	c.Status(http.StatusOK).Send(data)
}
