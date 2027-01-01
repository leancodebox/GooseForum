package middleware

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
)

// LimitJSONBody caps both the wire body and the decoded JSON before binding.
func LimitJSONBody(limit int64) fiber.Handler {
	return func(c fiber.Ctx) error {
		stream := c.BodyStream() != nil
		data, err := webctx.Body(c, limit)
		if err != nil {
			var tooLarge *http.MaxBytesError
			if !errors.As(err, &tooLarge) {
				return fiber.ErrBadRequest
			}
			return c.SendStatus(fiber.StatusRequestEntityTooLarge)
		}
		if stream {
			c.Request().SetBodyRaw(data)
		}
		if c.Get(fiber.HeaderContentEncoding) != "" {
			decoded, err := c.Bind().BodyBytes()
			if err != nil {
				var refusal *fiber.Error
				if errors.As(err, &refusal) {
					return refusal
				}
				return fiber.ErrBadRequest
			}
			if int64(len(decoded)) > limit {
				return c.SendStatus(fiber.StatusRequestEntityTooLarge)
			}
			c.Request().Header.Del(fiber.HeaderContentEncoding)
			c.Request().SetBodyRaw(decoded)
		}
		return c.Next()
	}
}
