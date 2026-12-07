package api

import (
	"errors"
	"net/http"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/mailservice"
)

type templateRequest struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Locale   string `json:"locale"`
	Revision uint64 `json:"revision"`
	Reset    bool   `json:"reset"`
}

func ListTemplates(req component.BetterRequest[templateRequest]) component.Response {
	v, err := mailservice.Templates(req.Params.Locale)
	if err != nil {
		return component.FailResponseError(err)
	}
	return component.SuccessResponse(v)
}

func PreviewTemplate(req component.BetterRequest[templateRequest]) component.Response {
	p := req.Params
	v, err := mailservice.PreviewTemplate(p.ID, p.Source, p.Locale)
	if err != nil {
		return templateFailure(http.StatusUnprocessableEntity, err)
	}
	return component.SuccessResponse(v)
}

func SaveTemplate(req component.BetterRequest[templateRequest]) component.Response {
	p := req.Params
	saved, err := mailservice.SaveTemplate(p.ID, p.Source, p.Reset, p.Revision, req.UserId)
	if err != nil {
		if errors.Is(err, mailservice.ErrTemplateTooLarge) {
			return templateFailure(http.StatusUnprocessableEntity, err)
		}
		if errors.Is(err, mailservice.ErrTemplateChanged) {
			return templateFailure(http.StatusConflict, err)
		}
		return component.FailResponseError(err)
	}
	return component.SuccessResponse(saved)
}

func TestTemplate(req component.BetterRequest[templateRequest]) component.Response {
	u, err := req.GetUser()
	if err != nil {
		return component.FailResponseError(err)
	}
	if u.ActivatedAt == nil || u.Email == "" {
		return templateFailure(http.StatusBadRequest, errors.New("verified email address required"))
	}
	p := req.Params
	if err = mailservice.TestTemplate(p.ID, p.Source, p.Locale, u.Email); err != nil {
		return component.FailResponseError(err)
	}
	return component.SuccessResponse(nil)
}

func templateFailure(status int, err error) component.Response {
	data := component.FailData()
	data.Message = err.Error()
	return component.BuildResponse(status, data)
}
