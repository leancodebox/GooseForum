package api

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

type postMarkdownPreviewReq struct {
	Content       string `json:"content"`
	SourceVersion uint8  `json:"sourceVersion" validate:"oneof=0 1"`
}

func PreviewPostMarkdown(req component.BetterRequest[postMarkdownPreviewReq]) component.Response {
	settings := hotdataserve.GetPostingSettingsConfigCache()
	if response, invalid := validateTextLength(req.Params.Content, 0, settings.TextControl.MaxPostLength, component.MessageTopicContentTooShort, component.MessageTopicContentTooLong); invalid {
		return response
	}
	return component.SuccessResponse(markdown2html.PostMarkdownToHTMLVersion(req.Params.Content, req.Params.SourceVersion))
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
