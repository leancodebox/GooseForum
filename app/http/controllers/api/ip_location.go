package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/service/iplocationservice"
)

func IPLocationStatus() component.Response {
	return component.SuccessResponse(iplocationservice.Current())
}

func SaveIPLocation(c *gin.Context) {
	req := c.Request
	req.Body = http.MaxBytesReader(c.Writer, req.Body, 2*iplocationservice.MaxFileSize+(1<<20))
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		c.JSON(http.StatusBadRequest, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer req.MultipartForm.RemoveAll()
	err := iplocationservice.Save(req.Context(), c.GetUint64("userId"), req.MultipartForm)
	switch {
	case errors.Is(err, pageConfig.ErrSettingsConflict):
		c.JSON(http.StatusConflict, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case errors.Is(err, iplocation.ErrDatabase):
		c.JSON(http.StatusBadRequest, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case err != nil:
		c.JSON(http.StatusInternalServerError, component.FailDataCode(component.MessageUploadSaveFailed, nil))
	default:
		c.JSON(http.StatusOK, component.SuccessData(iplocationservice.Current()))
	}
}

type LocationTestRequest struct {
	IP string `json:"ip"`
}

func TestIPLocationQuery(req component.BetterRequest[LocationTestRequest]) component.Response {
	if _, ok := iplocation.PublicIP(req.Params.IP); !ok {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	return component.SuccessResponse(iplocationservice.Lookup(req.GinContext.Request.Context(), req.Params.IP))
}
