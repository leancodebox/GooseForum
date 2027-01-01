package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/routegroup"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	f "github.com/leancodebox/GooseForum/app/service/filestorage"
)

func storageBody(c fiber.Ctx, v any) bool {
	if webctx.MediaType(c) != fiber.MIMEApplicationJSON || webctx.StrictJSON(c, 32<<10, v) != nil {
		c.Status(400).JSON(fiber.Map{"code": 1, "message": "Invalid storage request"})
		return false
	}
	return true
}

func storageReply(c fiber.Ctx, v any, err error) {
	if c.Method() != "GET" {
		slog.Info("storage administration", "route", c.Route().Path, "id", c.Params("id"), "success", err == nil)
	}
	if err != nil {
		status := 400
		msg := "Storage operation failed. Check the settings and credentials."
		if errors.Is(err, f.ErrConflict) {
			status = 409
			msg = "Storage settings changed or connection is in use."
		}
		var messageCode component.MessageCode
		if errors.Is(err, configbroadcast.ErrPublish) {
			status = http.StatusServiceUnavailable
			messageCode = component.MessageConfigPublishFailed
			msg = "Storage settings saved. Cross-instance notification failed."
		}
		if errors.Is(err, configbroadcast.ErrRefresh) {
			status = http.StatusServiceUnavailable
			messageCode = component.MessageConfigRefreshFailed
			msg = "Storage settings saved. Local refresh failed."
		}
		var probe *f.ProbeError
		if errors.As(err, &probe) {
			msg = probe.Error()
		}
		c.Status(status).JSON(component.ResultStruct{Code: component.FAIL, Message: msg, MessageCode: messageCode})
		return
	}
	c.Status(200).JSON(component.SuccessData(v))
}

func RegisterStorage(g *routegroup.Group) {
	g.Use(func(c fiber.Ctx) error { c.Set("Cache-Control", "no-store"); return c.Next() })
	g.Get("settings", func(c fiber.Ctx) { v, err := f.StorageOverview(c.Context()); storageReply(c, v, err) })
	save := func(c fiber.Ctx) {
		var in f.ConnectionInput
		if !storageBody(c, &in) {
			return
		}
		id, err := f.SaveConnection(c.Context(), c.Params("id"), in)
		storageReply(c, fiber.Map{"id": id, "revision": in.Revision + 1}, err)
	}
	g.Post("connections", save)
	g.Patch("connections/:id", save)
	g.Put("settings", func(c fiber.Ctx) {
		var s p.Settings
		if !storageBody(c, &s) {
			return
		}
		storageReply(c, fiber.Map{"revision": s.Revision + 1}, f.SelectConnections(c.Context(), s))
	})
	setArchived := func(archived bool) func(fiber.Ctx) {
		return func(c fiber.Ctx) {
			var s struct {
				Revision uint64 `json:"revision"`
			}
			if !storageBody(c, &s) {
				return
			}
			storageReply(c, fiber.Map{"revision": s.Revision + 1}, f.SetArchived(c.Context(), c.Params("id"), s.Revision, archived))
		}
	}
	g.Post("connections/:id/archive", setArchived(true))
	g.Post("connections/:id/restore", setArchived(false))
	g.Post("connections/:id/test", func(c fiber.Ctx) {
		var adminID uint64
		if c.Query("browser") == "true" {
			adminID = fiber.Locals[uint64](c, "userId")
		}
		session, err := f.TestStorageUpload(c.Context(), c.Params("id"), adminID)
		if session == nil {
			storageReply(c, true, err)
			return
		}
		storageReply(c, fiber.Map{"name": session.Metadata.Name, "upload": session.Upload}, nil)
	})
	g.Post("connections/:id/test/finish", func(c fiber.Ctx) {
		var input struct {
			Name     string `json:"name"`
			Uploaded bool   `json:"uploaded"`
		}
		if !storageBody(c, &input) {
			return
		}
		storageReply(c, true, f.FinishStorageProbe(c.Context(), c.Params("id"), input.Name, fiber.Locals[uint64](c, "userId"), input.Uploaded))
	})
}
