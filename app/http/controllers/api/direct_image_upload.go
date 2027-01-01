package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/attachmentservice"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/fileusageservice"
)

type directImageUploadInitRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

type directImageUploadCompleteRequest struct {
	Name string `json:"name"`
}

type directImageUploadInitResult struct {
	Mode   string                    `json:"mode"`
	Name   string                    `json:"name,omitempty"`
	Upload *filestorage.DirectUpload `json:"upload,omitempty"`
}

func InitDirectImageUpload(c fiber.Ctx) {
	initDirectImageUpload(c, false)
}

func InitDirectAdminImageUpload(c fiber.Ctx) {
	initDirectImageUpload(c, true)
}

func initDirectImageUpload(c fiber.Ctx, adminUpload bool) {
	var request directImageUploadInitRequest
	if err := c.Bind().JSON(&request); err != nil {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestParseFailed, component.MessageParams{"error": err.Error()}))
		return
	}
	writer, err := filestorage.ImageWriter(c.Context())
	if err != nil {
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadSaveFailed, nil))
		return
	}
	if !writer.SupportsDirectUpload() {
		c.Status(http.StatusOK).JSON(component.SuccessDataCode(directImageUploadInitResult{Mode: "proxy"}, component.MessageOperationSuccess, nil))
		return
	}
	userId := fiber.Locals[uint64](c, "userId")
	var policy *imageUploadPolicy
	var failure *imageUploadFailure
	if adminUpload {
		policy, failure = resolveAdminImageUploadPolicy(userId)
	} else {
		policy, failure = resolveImageUploadPolicy(userId)
	}
	if failure != nil {
		c.Status(failure.Status).JSON(failure.Data)
		return
	}
	contentType, failure := policy.Validate(request.Filename, request.Size, request.ContentType)
	if failure != nil {
		c.Status(failure.Status).JSON(failure.Data)
		return
	}
	name := filestorage.NewUploadName(request.Filename, time.Now().Format("2006/01/02"))
	session, err := writer.BeginDirectUpload(c.Context(), filestorage.DirectUploadRequest{
		Name: name, ContentType: contentType, Size: request.Size, UserId: userId,
	})
	if err != nil {
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadSaveFailed, nil))
		return
	}
	c.Status(http.StatusOK).JSON(component.SuccessDataCode(directImageUploadInitResult{
		Mode: "direct", Name: session.Metadata.Name, Upload: &session.Upload,
	}, component.MessageOperationSuccess, nil))
}

func CompleteDirectImageUpload(c fiber.Ctx) {
	completeDirectImageUpload(c, false)
}

func CompleteDirectAdminImageUpload(c fiber.Ctx) {
	completeDirectImageUpload(c, true)
}

func completeDirectImageUpload(c fiber.Ctx, adminUpload bool) {
	var request directImageUploadCompleteRequest
	if err := c.Bind().JSON(&request); err != nil || request.Name == "" || strings.HasPrefix(request.Name, attachmentservice.ObjectPrefix) {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	userId := fiber.Locals[uint64](c, "userId")
	if !adminUpload {
		if _, failure := resolveImageUploadPolicyStage(userId, false, true); failure != nil {
			c.Status(failure.Status).JSON(failure.Data)
			return
		}
	}
	metadata, err := filestorage.CompleteDirectUpload(c.Context(), filestorage.CompleteDirectUploadRequest{
		Name: request.Name, UserId: userId,
		Validator: func(reader io.Reader, contentType string) error {
			err := validateUploadedImage(reader, contentType)
			if errors.Is(err, errInvalidImageContent) {
				return errors.Join(filestorage.ErrDirectUploadInvalidObject, err)
			}
			return err
		},
	})
	if err != nil {
		writeDirectUploadError(c, err)
		return
	}
	if adminUpload {
		if err := fileusageservice.AddAdminUpload(userId, metadata.Name); err != nil {
			c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadSaveFailed, nil))
			return
		}
	} else if err := fileusageservice.AddUploadOwner(userId, metadata.Name); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Context()), 5*time.Second)
		cleanupErr := filestorage.Delete(cleanupCtx, metadata.Name)
		cancel()
		if cleanupErr != nil {
			slog.Error("delete direct upload after owner usage failure", "fileName", metadata.Name, "err", cleanupErr)
		}
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadSaveFailed, nil))
		return
	}
	c.Status(http.StatusOK).JSON(component.SuccessDataCode(map[string]any{
		"url": metadata.GetAccessPath(), "filename": metadata.Name, "objectName": metadata.Name, "size": metadata.Size,
	}, component.MessageUploadSuccess, nil))
}

func AbortDirectImageUpload(c fiber.Ctx) {
	var request directImageUploadCompleteRequest
	if err := c.Bind().JSON(&request); err != nil || request.Name == "" || strings.HasPrefix(request.Name, attachmentservice.ObjectPrefix) {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}
	err := filestorage.AbortDirectUpload(c.Context(), filestorage.CompleteDirectUploadRequest{
		Name: request.Name, UserId: fiber.Locals[uint64](c, "userId"),
	})
	if err != nil {
		writeDirectUploadError(c, err)
		return
	}
	c.Status(http.StatusOK).JSON(component.SuccessDataCode(true, component.MessageOperationSuccess, nil))
}

func writeDirectUploadError(c fiber.Ctx, err error) {
	switch {
	case errors.Is(err, filestorage.ErrDirectUploadOwnerMismatch):
		c.Status(http.StatusNotFound).JSON(component.FailDataCode(component.MessagePageNotFound, nil))
	case errors.Is(err, filestorage.ErrDirectUploadInvalidObject):
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageUploadInvalidImage, nil))
	case errors.Is(err, filestorage.ErrDirectUploadUnsupported):
		c.Status(http.StatusConflict).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
	default:
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadSaveFailed, nil))
	}
}
