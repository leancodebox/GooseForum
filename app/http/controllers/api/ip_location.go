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
	processIPLocation(c, false)
}

func PreviewIPLocation(c *gin.Context) {
	processIPLocation(c, true)
}

func processIPLocation(c *gin.Context, preview bool) {
	req := c.Request
	req.Body = http.MaxBytesReader(c.Writer, req.Body, 2*iplocationservice.MaxFileSize+(1<<20))
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		c.JSON(http.StatusBadRequest, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer req.MultipartForm.RemoveAll()
	var err error
	var result any
	if preview {
		result, err = iplocationservice.Preview(req.Context(), req.MultipartForm)
	} else {
		err = iplocationservice.Save(req.Context(), c.GetUint64("userId"), req.MultipartForm)
		result = iplocationservice.Current()
	}
	switch {
	case errors.Is(err, pageConfig.ErrSettingsConflict):
		c.JSON(http.StatusConflict, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case errors.Is(err, iplocation.ErrXDBColumns):
		c.JSON(http.StatusUnprocessableEntity, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case errors.Is(err, iplocation.ErrDatabase):
		c.JSON(http.StatusBadRequest, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	case err != nil:
		c.JSON(http.StatusInternalServerError, component.FailDataCode(component.MessageUploadSaveFailed, nil))
	default:
		c.JSON(http.StatusOK, component.SuccessData(result))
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
