package api

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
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
	return component.SuccessResponse(sitebundle.Site.AdminCatalog(sitebundle.Site.Overview()))
}

func ThemeOverview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, component.SuccessData(sitebundle.Site.AdminCatalog(sitebundle.Site.Overview())))
}

func InspectTheme(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, sitebundle.MaxSize+(1<<20))
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(400, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer file.Close()
	data, err := sitebundle.ReadArchive(file, "")
	var result sitebundle.Inspection
	if err == nil {
		result, err = sitebundle.Site.Inspect(c.PostForm("kind"), c.PostForm("digest"), data)
	}
	if err != nil {
		res := themeResult(c, sitebundle.Catalog{}, err)
		c.JSON(res.Code, res.Data)
		return
	}
	c.JSON(200, component.SuccessData(result))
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
	data, err := sitebundle.ReadArchive(file, c.PostForm("expectedDigest"))
	if err != nil {
		c.JSON(422, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	catalog, err := sitebundle.Change(c.Request.Context(), c.GetUint64("userId"), gen, "install", "", bytes.NewReader(data), nil)
	response := themeResult(c, catalog, err)
	c.JSON(response.Code, response.Data)
}

type CheckThemeRequest struct {
	ChangeThemeRequest
	Action string `json:"action" binding:"required,oneof=activate rollback"`
}

func CheckTheme(req component.BetterRequest[CheckThemeRequest]) component.Response {
	p := req.Params
	c := req.GinContext
	c.Header("Cache-Control", "no-store")
	result, err := sitebundle.Site.Check(*p.Generation, p.Action, p.Digest, p.PreviousRevision, releaseCheck(c, p.Digest))
	if err != nil {
		return themeResult(c, sitebundle.Catalog{}, err)
	}
	return component.SuccessResponse(result)
}

type ChangeThemeRequest struct {
	PreviousRevision *uint64 `json:"previousRevision"`
	Generation       *uint64 `json:"generation" binding:"required"`
	Digest           string  `json:"digest" binding:"required"`
}

func ChangeTheme(req component.BetterRequest[ChangeThemeRequest]) component.Response {
	c := req.GinContext
	action := path.Base(c.FullPath())
	current := sitebundle.Site.Overview()
	if current.Generation != *req.Params.Generation || action == "rollback" && current.PreviousRevision != nil && (req.Params.PreviousRevision == nil || *current.PreviousRevision != *req.Params.PreviousRevision) {
		return themeResult(c, current, themecatalog.ErrConflict)
	}
	var ready sitebundle.ReleaseReady
	if action != "remove" {
		ready = releaseCheck(c, req.Params.Digest)
	}
	catalog, err := sitebundle.Change(c.Request.Context(), req.UserId, *req.Params.Generation, action, req.Params.Digest, nil, ready)
	return themeResult(c, catalog, err)
}

func releaseCheck(c *gin.Context, digest string) sitebundle.ReleaseReady {
	if digest == sitebundle.Builtin {
		return nil
	}
	return cluster.Nodes(c.Request.Context()).ReleaseReady
}

func ThemeProfile(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	p, err := sitebundle.Site.Profile(c.Query("digest"))
	if err == nil {
		c.JSON(200, component.SuccessData(p))
		return
	}
	res := themeResult(c, sitebundle.Catalog{}, err)
	c.JSON(res.Code, res.Data)
}
func SaveThemeProfile(c *gin.Context) {
	var req struct {
		Generation *uint64           `json:"generation"`
		Digest     string            `json:"digest"`
		Mode       string            `json:"mode"`
		Values     sitebundle.Values `json:"values"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
	if err != nil || jsonv2.Unmarshal(data, &req, jsonv2.RejectUnknownMembers(true)) != nil || req.Generation == nil {
		c.JSON(400, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	if *req.Generation != sitebundle.Site.Overview().Generation {
		c.JSON(409, component.FailDataCode(component.MessageOperationFailed, nil))
		return
	}
	var ready sitebundle.ReleaseReady
	if req.Mode == "publish" {
		ready = releaseCheck(c, req.Digest)
	}
	catalog, err := sitebundle.SaveProfile(c.Request.Context(), c.GetUint64("userId"), *req.Generation, req.Mode, req.Digest, req.Values, ready)
	result := themeResult(c, catalog, err)
	c.JSON(result.Code, result.Data)
}

func ThemePlugins(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var e sitebundle.PluginEdit
	var view sitebundle.PluginView
	var err error
	if c.Request.Method == "GET" {
		e.Digest = c.Query("digest")
		view, err = sitebundle.Site.Plugins(e)
	} else {
		var data []byte
		if path.Base(c.FullPath()) == "install" {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, sitebundle.MaxSize+(1<<20))
			file, _, openErr := c.Request.FormFile("file")
			if openErr != nil {
				c.JSON(400, component.FailDataCode(component.MessageRequestInvalidParams, nil))
				return
			}
			defer file.Close()
			e.Digest = c.PostForm("digest")
			gen, parseErr := strconv.ParseUint(c.PostForm("generation"), 10, 64)
			if parseErr != nil {
				c.JSON(400, component.FailDataCode(component.MessageRequestInvalidParams, nil))
				return
			}
			e.Generation = &gen
			data, err = sitebundle.ReadArchive(file, c.PostForm("expectedDigest"))
		} else {
			err = jsonv2.UnmarshalRead(http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10), &e, jsonv2.RejectUnknownMembers(true))
		}
		if err != nil || e.Generation == nil {
			c.JSON(400, component.FailDataCode(component.MessageRequestInvalidParams, nil))
			return
		}
		current := sitebundle.Site.Overview()
		if current.Generation != *e.Generation {
			c.JSON(409, component.FailDataCode(component.MessageOperationFailed, nil))
			return
		}
		var ready sitebundle.ReleaseReady
		if data == nil && e.Digest == current.Active {
			ready = releaseCheck(c, e.Digest)
		}
		view, err = sitebundle.ChangePlugin(c.Request.Context(), c.GetUint64("userId"), e, data, ready)
		if err == nil {
			slog.Info("theme plugin change", "user", c.GetUint64("userId"), "theme", e.Digest, "generation", view.Generation)
		}
	}
	if err != nil {
		response := themeResult(c, sitebundle.Catalog{}, err)
		c.JSON(response.Code, response.Data)
		return
	}
	c.JSON(200, component.SuccessData(sitebundle.Site.AdminPlugins(e.Digest, view)))
}

func themeResult(c *gin.Context, catalog sitebundle.Catalog, err error) component.Response {
	var field *sitebundle.FieldError
	switch {
	case errors.Is(err, sitebundle.ErrPluginPending):
		return component.BuildResponse(412, component.FailDataCode(component.MessageOperationFailed, nil))
	case errors.As(err, &field):
		return component.BuildResponse(422, component.FailDataCode(component.MessageRequestInvalidParams, component.MessageParams{"path": field.Path, "code": field.Code}))
	case err == nil:
		slog.Info("site theme change", "action", c.FullPath(), "user", c.GetUint64("userId"), "generation", catalog.Generation, "active", catalog.Active)
		return component.SuccessResponse(sitebundle.Site.AdminCatalog(catalog))
	case errors.Is(err, themecatalog.ErrConflict):
		return component.BuildResponse(http.StatusConflict, component.FailDataCode(component.MessageOperationFailed, nil))
	case errors.Is(err, sitebundle.ErrInvalid):
		return component.BuildResponse(http.StatusUnprocessableEntity, component.FailDataCode(component.MessageRequestInvalidParams, nil))
	default:
		slog.Error("site theme change failed", "err", err)
		return component.BuildResponse(http.StatusInternalServerError, component.FailDataCode(component.MessageOperationFailed, nil))
	}
}
