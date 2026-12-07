package api

import (
	"unicode"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/usersearchservice"
)

type MentionUsersReq struct {
	Query string `form:"query" json:"query"`
}

func MentionUsers(req component.BetterRequest[MentionUsersReq]) component.Response {
	if req.UserId == 0 {
		return component.FailResponseCode(component.MessagePermissionDenied, nil)
	}
	query := req.Params.Query
	if utf8.RuneCountInString(query) > 32 {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	for _, char := range query {
		if !(unicode.IsLetter(char) || unicode.IsNumber(char) || unicode.IsMark(char) || char == '_' || char == '-') {
			return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
		}
	}
	hits, err := usersearchservice.Search(req.GinContext.Request.Context(), query, users.MentionSearch, 0, 8)
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(hits)
}
