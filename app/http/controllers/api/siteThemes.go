package api

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"github.com/leancodebox/GooseForum/app/service/cluster"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
)

func ResyncThemes(req component.BetterRequest[component.Null]) component.Response {
	if err := sitebundle.Resync(req.Ctx.Context()); err != nil {
		return component.FailResponse()
	}
	return component.SuccessResponse(sitebundle.Site.AdminCatalog(sitebundle.Site.Overview()))
}

func ThemeOverview(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	c.Status(http.StatusOK).JSON(component.SuccessData(sitebundle.Site.AdminCatalog(sitebundle.Site.Overview())))
}

func themeArchive(c fiber.Ctx) (multipart.File, url.Values, func(), error) {
	form, err := webctx.ReadForm(c, sitebundle.MaxSize+(1<<20), 1<<20)
	if err != nil {
		return nil, nil, nil, err
	}
	files := form.File["file"]
	if len(files) == 0 {
		form.RemoveAll()
		return nil, nil, nil, http.ErrMissingFile
	}
	file, err := files[0].Open()
	if err != nil {
		form.RemoveAll()
		return nil, nil, nil, err
	}
	return file, form.Value, func() { file.Close(); form.RemoveAll() }, nil
}

func InspectTheme(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	file, fields, cleanup, err := themeArchive(c)
	if err != nil {
		c.Status(400).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer cleanup()
	data, err := sitebundle.ReadArchive(file, "")
	var result sitebundle.Inspection
	if err == nil {
		result, err = sitebundle.Site.Inspect(fields.Get("kind"), fields.Get("digest"), data)
	}
	if err != nil {
		res := themeResult(c, sitebundle.Catalog{}, err)
		c.Status(res.Code).JSON(res.Data)
		return
	}
	c.Status(200).JSON(component.SuccessData(result))
}

func InstallTheme(c fiber.Ctx) {
	file, fields, cleanup, err := themeArchive(c)
	if err != nil {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	defer cleanup()
	gen, err := strconv.ParseUint(fields.Get("generation"), 10, 64)
	if err != nil {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	data, err := sitebundle.ReadArchive(file, fields.Get("expectedDigest"))
	if err != nil {
		c.Status(422).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	catalog, err := sitebundle.Change(c.Context(), fiber.Locals[uint64](c, "userId"), gen, "install", "", bytes.NewReader(data), nil)
	response := themeResult(c, catalog, err)
	c.Status(response.Code).JSON(response.Data)
}

type CheckThemeRequest struct {
	ChangeThemeRequest
	Action string `json:"action" binding:"required,oneof=activate"`
}

func CheckTheme(req component.BetterRequest[CheckThemeRequest]) component.Response {
	p := req.Params
	c := req.Ctx
	c.Set("Cache-Control", "no-store")
	result, err := sitebundle.Site.Check(*p.Generation, p.Action, p.Digest, releaseCheck(c, p.Digest))
	if err != nil {
		return themeResult(c, sitebundle.Catalog{}, err)
	}
	return component.SuccessResponse(result)
}

type ChangeThemeRequest struct {
	Generation *uint64 `json:"generation" binding:"required"`
	Digest     string  `json:"digest" binding:"required"`
}

func ChangeTheme(req component.BetterRequest[ChangeThemeRequest]) component.Response {
	c := req.Ctx
	action := path.Base(c.Route().Path)
	current := sitebundle.Site.Overview()
	if current.Generation != *req.Params.Generation {
		return themeResult(c, current, themecatalog.ErrConflict)
	}
	var ready sitebundle.ReleaseReady
	if action != "remove" {
		ready = releaseCheck(c, req.Params.Digest)
	}
	catalog, err := sitebundle.Change(c.Context(), req.UserId, *req.Params.Generation, action, req.Params.Digest, nil, ready)
	return themeResult(c, catalog, err)
}

func releaseCheck(c fiber.Ctx, digest string) sitebundle.ReleaseReady {
	return cluster.Nodes(c.Context()).ReleaseReady
}

func ThemeProfile(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	p, err := sitebundle.Site.Profile(c.Query("digest"))
	if err == nil {
		c.Status(200).JSON(component.SuccessData(p))
		return
	}
	res := themeResult(c, sitebundle.Catalog{}, err)
	c.Status(res.Code).JSON(res.Data)
}
func SaveThemeProfile(c fiber.Ctx) {
	var req struct {
		Generation *uint64           `json:"generation"`
		Digest     string            `json:"digest"`
		Values     sitebundle.Values `json:"values"`
	}
	data, err := webctx.Body(c, 128<<10)
	if err != nil || jsonv2.Unmarshal(data, &req, jsonv2.RejectUnknownMembers(true)) != nil || req.Generation == nil {
		c.Status(400).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	current := sitebundle.Site.Overview()
	if *req.Generation != current.Generation {
		c.Status(409).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
		return
	}
	ready := releaseCheck(c, current.Active)
	catalog, err := sitebundle.SaveProfile(c.Context(), fiber.Locals[uint64](c, "userId"), *req.Generation, req.Digest, req.Values, ready)
	result := themeResult(c, catalog, err)
	c.Status(result.Code).JSON(result.Data)
}

func ThemePlugins(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	var e sitebundle.PluginEdit
	var view sitebundle.PluginView
	var err error
	if c.Method() == "GET" {
		e.Digest = c.Query("digest")
		view, err = sitebundle.Site.Plugins(e)
	} else {
		var data []byte
		if path.Base(c.Route().Path) == "install" {
			file, fields, cleanup, openErr := themeArchive(c)
			if openErr != nil {
				c.Status(400).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
				return
			}
			defer cleanup()
			e.Digest = fields.Get("digest")
			gen, parseErr := strconv.ParseUint(fields.Get("generation"), 10, 64)
			if parseErr != nil {
				c.Status(400).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
				return
			}
			e.Generation = &gen
			data, err = sitebundle.ReadArchive(file, fields.Get("expectedDigest"))
		} else {
			err = jsonv2.UnmarshalRead(webctx.LimitedBody(c, 256<<10), &e, jsonv2.RejectUnknownMembers(true))
		}
		if err != nil || e.Generation == nil {
			c.Status(400).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
			return
		}
		current := sitebundle.Site.Overview()
		if current.Generation != *e.Generation {
			c.Status(409).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
			return
		}
		var ready sitebundle.ReleaseReady
		if data == nil {
			ready = releaseCheck(c, current.Active)
		}
		view, err = sitebundle.ChangePlugin(c.Context(), fiber.Locals[uint64](c, "userId"), e, data, ready)
		if err == nil {
			slog.Info("theme plugin change", "user", fiber.Locals[uint64](c, "userId"), "theme", e.Digest, "generation", view.Generation)
		}
	}
	if err != nil {
		response := themeResult(c, sitebundle.Catalog{}, err)
		c.Status(response.Code).JSON(response.Data)
		return
	}
	c.Status(200).JSON(component.SuccessData(sitebundle.Site.AdminPlugins(e.Digest, view)))
}

func themeResult(c fiber.Ctx, catalog sitebundle.Catalog, err error) component.Response {
	var field *sitebundle.FieldError
	switch {
	case errors.Is(err, sitebundle.ErrPluginPending):
		return component.BuildResponse(412, component.FailDataCode(component.MessageOperationFailed, nil))
	case errors.As(err, &field):
		return component.BuildResponse(422, component.FailDataCode(component.MessageRequestInvalidParams, component.MessageParams{"path": field.Path, "code": field.Code}))
	case err == nil:
		slog.Info("site theme change", "action", c.Route().Path, "user", fiber.Locals[uint64](c, "userId"), "generation", catalog.Generation, "active", catalog.Active)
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
