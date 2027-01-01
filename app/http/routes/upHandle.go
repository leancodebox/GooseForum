package routes

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/validate"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/valyala/fasthttp"
)

// withoutParams wraps handlers that do not need request parameters.
func withoutParams(action func() component.Response) fiber.Handler {
	return func(c fiber.Ctx) error {
		response := action()
		return c.Status(response.Code).JSON(response.Data)
	}
}

type inputSource uint8

const (
	optionalBody inputSource = iota
	requiredBody
	jsonBody
	queryParams
)

// endpoint preserves the forum response envelope and the distinction between
// malformed input (400) and business validation errors (200).
func endpoint[T any](source inputSource, action func(component.BetterRequest[T]) component.Response) fiber.Handler {
	return func(c fiber.Ctx) error {
		var params T
		var err error
		switch source {
		case queryParams:
			err = c.Bind().Query(&params)
		case jsonBody:
			err = c.Bind().JSON(&params)
		default:
			switch webctx.MediaType(c) {
			case "application/msgpack", "application/x-msgpack":
				return c.Status(fiber.StatusUnsupportedMediaType).JSON(component.FailDataCode(component.MessageRequestInvalidFormat, nil))
			case fiber.MIMEApplicationJSON:
				// An omitted JSON body is allowed on legacy POSTs. Decide before
				// binding so a failed read or validation cannot look like omission.
				omitted := source == optionalBody && c.ContentLength() == 0 &&
					(c.BodyStream() != nil || len(c.Request().Body()) == 0) && c.Get(fiber.HeaderContentEncoding) == ""
				if !omitted {
					err = c.Bind().JSON(&params)
				}
			default:
				err = c.Bind().Form(&params)
			}
		}
		if err != nil {
			if errors.Is(err, fiber.ErrRequestEntityTooLarge) || errors.Is(err, fasthttp.ErrBodyTooLarge) {
				return c.SendStatus(fiber.StatusRequestEntityTooLarge)
			}
			return c.Status(fiber.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestParseFailed, component.MessageParams{"error": err.Error()}))
		}
		if err := validate.Valid(params); err != nil {
			return c.Status(http.StatusOK).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		}

		response := action(component.BetterRequest[T]{
			Params: params,
			UserId: fiber.Locals[uint64](c, "userId"),
			Ctx:    c,
		})
		return c.Status(response.Code).JSON(response.Data)
	}
}
