package api

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/service/iplocationservice"
)

func IPLocationStatus() component.Response {
	return component.SuccessResponse(iplocationservice.Current())
}

func SaveIPLocation(c fiber.Ctx) {
	processIPLocation(c, false)
}

func PreviewIPLocation(c fiber.Ctx) {
	processIPLocation(c, true)
}

func processIPLocation(c fiber.Ctx, preview bool) {
	form, err := webctx.ReadForm(c, 2*iplocationservice.MaxFileSize+(1<<20), 1<<20)
	if err != nil {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer form.RemoveAll()

	var result any
	if preview {
		result, err = iplocationservice.Preview(c.Context(), form)
	} else {
		err = iplocationservice.Save(c.Context(), fiber.Locals[uint64](c, "userId"), form)
		result = iplocationservice.Current()
	}
	switch {
	case errors.Is(err, pageConfig.ErrSettingsConflict):
		c.Status(http.StatusConflict).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case errors.Is(err, iplocation.ErrXDBColumns):
		c.Status(http.StatusUnprocessableEntity).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case errors.Is(err, iplocation.ErrDatabase):
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case err != nil:
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadSaveFailed, nil))
	default:
		c.Status(http.StatusOK).JSON(component.SuccessData(result))
	}
}

type LocationTestRequest struct {
	IP string `json:"ip"`
}

func TestIPLocationQuery(req component.BetterRequest[LocationTestRequest]) component.Response {
	if _, ok := iplocation.PublicIP(req.Params.IP); !ok {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	return component.SuccessResponse(iplocationservice.Lookup(req.Ctx.Context(), req.Params.IP))
}
