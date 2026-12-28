package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	f "github.com/leancodebox/GooseForum/app/service/filestorage"
)

func storageBody(c *gin.Context, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10))
	dec.DisallowUnknownFields()
	if c.ContentType() != "application/json" || dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		c.JSON(400, gin.H{"code": 1, "message": "Invalid storage request"})
		return false
	}
	return true
}

func storageReply(c *gin.Context, v any, err error) {
	if c.Request.Method != "GET" {
		slog.Info("storage administration", "route", c.FullPath(), "id", c.Param("id"), "success", err == nil)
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
		c.JSON(status, component.ResultStruct{Code: component.FAIL, Message: msg, MessageCode: messageCode})
		return
	}
	c.JSON(200, component.SuccessData(v))
}

func RegisterStorage(g *gin.RouterGroup) {
	g.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	g.GET("settings", func(c *gin.Context) { v, err := f.StorageOverview(c.Request.Context()); storageReply(c, v, err) })
	save := func(c *gin.Context) {
		var in f.ConnectionInput
		if !storageBody(c, &in) {
			return
		}
		id, err := f.SaveConnection(c.Request.Context(), c.Param("id"), in)
		storageReply(c, gin.H{"id": id, "revision": in.Revision + 1}, err)
	}
	g.POST("connections", save)
	g.PATCH("connections/:id", save)
	g.PUT("settings", func(c *gin.Context) {
		var s p.Settings
		if !storageBody(c, &s) {
			return
		}
		storageReply(c, gin.H{"revision": s.Revision + 1}, f.SelectConnections(c.Request.Context(), s))
	})
	setArchived := func(archived bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			var s struct {
				Revision uint64 `json:"revision"`
			}
			if !storageBody(c, &s) {
				return
			}
			storageReply(c, gin.H{"revision": s.Revision + 1}, f.SetArchived(c.Request.Context(), c.Param("id"), s.Revision, archived))
		}
	}
	g.POST("connections/:id/archive", setArchived(true))
	g.POST("connections/:id/restore", setArchived(false))
	g.POST("connections/:id/test", func(c *gin.Context) {
		var adminID uint64
		if c.Query("browser") == "true" {
			adminID = c.GetUint64("userId")
		}
		session, err := f.TestStorageUpload(c.Request.Context(), c.Param("id"), adminID)
		if session == nil {
			storageReply(c, true, err)
			return
		}
		storageReply(c, gin.H{"name": session.Metadata.Name, "upload": session.Upload}, nil)
	})
	g.POST("connections/:id/test/finish", func(c *gin.Context) {
		var input struct {
			Name     string `json:"name"`
			Uploaded bool   `json:"uploaded"`
		}
		if !storageBody(c, &input) {
			return
		}
		storageReply(c, true, f.FinishStorageProbe(c.Request.Context(), c.Param("id"), input.Name, c.GetUint64("userId"), input.Uploaded))
	})
}
