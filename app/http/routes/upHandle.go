package routes

import (
	"io"
	"mime"
	"net/http"

	"github.com/leancodebox/GooseForum/app/bundles/validate"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"

	"github.com/gin-gonic/gin"
)

// ginUpNP wraps handlers that do not need request parameters.
func ginUpNP(action func() component.Response) func(c *gin.Context) {
	return func(c *gin.Context) {
		response := action()
		c.JSON(response.Code, response.Data)
	}
}

func UpButterReq[T any](action func(ctx component.BetterRequest[T]) component.Response) func(c *gin.Context) {
	return func(c *gin.Context) {
		bindFormOrBody(c, action, false)
	}
}

// UpJsonReq binds JSON request bodies.
func UpJsonReq[T any](action func(ctx component.BetterRequest[T]) component.Response) func(c *gin.Context) {
	return func(c *gin.Context) {
		bindAndExecute(c, c.ShouldBindJSON, action, true)
	}
}

// UpQueryReq binds query parameters.
func UpQueryReq[T any](action func(ctx component.BetterRequest[T]) component.Response) func(c *gin.Context) {
	return func(c *gin.Context) {
		bindAndExecute(c, c.ShouldBindQuery, action, true)
	}
}

// UpUriReq binds URI path parameters.
func UpUriReq[T any](action func(ctx component.BetterRequest[T]) component.Response) func(c *gin.Context) {
	return func(c *gin.Context) {
		bindAndExecute(c, c.ShouldBindUri, action, true)
	}
}

// UpFormReq binds form or multipart form data.
func UpFormReq[T any](action func(ctx component.BetterRequest[T]) component.Response) func(c *gin.Context) {
	return func(c *gin.Context) {
		bindFormOrBody(c, action, true)
	}
}

func bindFormOrBody[T any](c *gin.Context, action func(component.BetterRequest[T]) component.Response, strict bool) {
	mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	switch mediaType {
	case "application/msgpack", "application/x-msgpack":
		// Gin falls back to form binding when built with nomsgpack.
		c.JSON(http.StatusUnsupportedMediaType, component.FailDataCode(component.MessageRequestInvalidFormat, nil))
		return
	}
	bindAndExecute(c, c.ShouldBind, action, strict)
}

// bindAndExecute binds params, validates them, and executes the controller action.
func bindAndExecute[T any](c *gin.Context, binder func(any) error, action func(component.BetterRequest[T]) component.Response, strict bool) {
	userId := c.GetUint64("userId")
	var params T
	if err := binder(&params); err != nil {
		// Legacy actions can omit a body, but must not consume partially decoded input.
		emptyBody := err == io.EOF && c.Request.Body == http.NoBody
		if strict || (c.Request.Method == http.MethodPost && !emptyBody) {
			c.JSON(http.StatusBadRequest, component.FailDataCode(
				component.MessageRequestParseFailed,
				component.MessageParams{"error": err.Error()}))
			return
		}
	}
	if err := validate.Valid(params); err != nil {
		c.JSON(http.StatusOK, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	response := action(component.BetterRequest[T]{
		Params:     params,
		UserId:     userId,
		GinContext: c,
	})
	c.JSON(response.Code, response.Data)
}
