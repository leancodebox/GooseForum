package api

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/oneboxservice"
)

func GetOneboxStatus(req component.BetterRequest[component.Null]) component.Response {
	status, err := oneboxservice.ReadStatus(req.GinContext.Request.Context())
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(status)
}

type postMarkdownPreviewReq struct {
	EditPostID    uint64 `json:"editPostId"`
	CardsOnly     bool   `json:"cardsOnly"`
	Content       string `json:"content"`
	SourceVersion uint8  `json:"sourceVersion" validate:"oneof=0 1"`
}

func PreviewPostMarkdown(req component.BetterRequest[postMarkdownPreviewReq]) component.Response {
	settings := hotdataserve.GetPostingSettingsConfigCache()
	if response, invalid := validateTextLength(req.Params.Content, 0, settings.TextControl.MaxPostLength, component.MessageTopicContentTooShort, component.MessageTopicContentTooLong); invalid {
		return response
	}
	body := markdown2html.PostMarkdownToHTMLVersion(req.Params.Content, req.Params.SourceVersion)
	return component.SuccessResponse(oneboxservice.Preview(req.GinContext.Request.Context(), req.UserId, body, req.Params.CardsOnly, component.RequestLang(req.GinContext), req.Params.EditPostID))
}

type markdownPreviewReq struct {
	Content string `json:"content"`
}

func PreviewAnnouncementMarkdown(req component.BetterRequest[markdownPreviewReq]) component.Response {
	return component.SuccessResponse(markdown2html.MarkdownToHTML(req.Params.Content))
}

func PreviewAgreementMarkdown(req component.BetterRequest[markdownPreviewReq]) component.Response {
	return component.SuccessResponse(markdown2html.PostMarkdownToHTML(req.Params.Content))
}
