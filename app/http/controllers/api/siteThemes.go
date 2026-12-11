package api

import (
	"errors"
	"log/slog"
	"net/http"
	"path"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"github.com/leancodebox/GooseForum/app/service/cluster"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
)

func ResyncThemes(req component.BetterRequest[component.Null]) component.Response {
	if err := sitebundle.Resync(req.GinContext.Request.Context()); err != nil {
		return component.FailResponse()
	}
	return component.SuccessResponse(sitebundle.Site.Overview())
}

func ThemeOverview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, component.SuccessData(sitebundle.Site.Overview()))
}

func InstallTheme(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, sitebundle.MaxSize+(1<<20))
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer file.Close()
	gen, err := strconv.ParseUint(c.PostForm("generation"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	catalog, err := sitebundle.Change(c.Request.Context(), c.GetUint64("userId"), gen, "install", "", file)
	response := themeResult(c, catalog, err)
	c.JSON(response.Code, response.Data)
}

type ChangeThemeRequest struct {
	Generation *uint64 `json:"generation" binding:"required"`
	Digest     string  `json:"digest" binding:"required"`
}

func ChangeTheme(req component.BetterRequest[ChangeThemeRequest]) component.Response {
	c := req.GinContext
	action := path.Base(c.FullPath())
	if action != "remove" && req.Params.Digest != sitebundle.Builtin && !cluster.Nodes(c.Request.Context()).ThemeReady(*req.Params.Generation, req.Params.Digest) {
		return component.BuildResponse(http.StatusPreconditionFailed, component.FailDataCode(component.MessageOperationFailed, nil))
	}
	catalog, err := sitebundle.Change(c.Request.Context(), req.UserId, *req.Params.Generation, action, req.Params.Digest, nil)
	return themeResult(c, catalog, err)
}

func themeResult(c *gin.Context, catalog sitebundle.Catalog, err error) component.Response {
	switch {
	case err == nil:
		slog.Info("site theme change", "action", c.FullPath(), "user", c.GetUint64("userId"), "generation", catalog.Generation, "active", catalog.Active)
		return component.SuccessResponse(catalog)
	case errors.Is(err, themecatalog.ErrConflict):
		return component.BuildResponse(http.StatusConflict, component.FailDataCode(component.MessageOperationFailed, nil))
	case errors.Is(err, sitebundle.ErrInvalid):
		return component.BuildResponse(http.StatusUnprocessableEntity, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	default:
		slog.Error("site theme change failed", "err", err)
		return component.BuildResponse(http.StatusInternalServerError, component.FailDataCode(component.MessageOperationFailed, nil))
	}
}
