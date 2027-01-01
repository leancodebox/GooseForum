package api

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/service/attachmentservice"
	"github.com/leancodebox/GooseForum/app/service/fileaccessservice"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/imageuploadservice"
)

func GetFileByFileName(c fiber.Ctx) {
	filename := c.Params("*")
	if filename == "" {
		c.Status(http.StatusBadRequest).JSON(fiber.Map{
			"error":       "Invalid filename",
			"messageCode": component.MessageRequestInvalidParams,
		})
		return
	}
	filename = strings.TrimPrefix(filename, "/")

	if strings.HasPrefix(filename, attachmentservice.ObjectPrefix) {
		c.Status(http.StatusNotFound)
		return
	}
	metadata, err := filestorage.Stat(c.Context(), filename)
	if err != nil {
		c.Status(http.StatusNotFound).JSON(fiber.Map{
			"error":       "File not found",
			"messageCode": component.MessagePageNotFound,
		})
		return
	}
	decision, err := fileaccessservice.Resolve(component.LoginUserId(c), filename, metadata.UserId)
	if err != nil || !decision.Allowed {
		c.Status(http.StatusNotFound).JSON(fiber.Map{
			"error":       "File not found",
			"messageCode": component.MessagePageNotFound,
		})
		return
	}
	object, err := filestorage.Open(c.Context(), filename)
	if err != nil {
		c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "File not found", "messageCode": component.MessagePageNotFound})
		return
	}

	c.Set("Content-Disposition", "inline")
	if decision.Public {
		httputil.SetLongPublic(c)
	} else {
		c.Set("Cache-Control", "private, max-age=300")
		c.Set("Vary", "Cookie, Authorization")
	}
	c.Set("Content-Type", object.Metadata.ContentType)
	c.SendStream(object.Body, int(object.Metadata.Size))
}

// SaveImg handles image uploads with size and content checks.
func SaveImg(c fiber.Ctx) {
	saveImg(c, false)
}

func SaveAdminImg(c fiber.Ctx) {
	saveImg(c, true)
}

func saveImg(c fiber.Ctx, adminUpload bool) {
	userId := fiber.Locals[uint64](c, `userId`)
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

	file, err := c.FormFile("file")
	if err != nil {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageUploadFileMissing, nil))
		return
	}

	contentType, failure := policy.Validate(file.Filename, file.Size, "")
	if failure != nil {
		c.Status(failure.Status).JSON(failure.Data)
		return
	}

	src, err := file.Open()
	if err != nil {
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadReadFailed, nil))
		return
	}
	defer func() { _ = src.Close() }()

	fileData, err := io.ReadAll(io.LimitReader(src, policy.MaxSize+1))
	if err != nil {
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageUploadContentReadFailed, nil))
		return
	}
	if int64(len(fileData)) > policy.MaxSize {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(
			component.MessageUploadFileTooLarge,

			component.MessageParams{"maxSizeKb": policy.MaxSize / 1024}))
		return
	}
	if err := validateUploadedImage(bytes.NewReader(fileData), contentType); err != nil {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageUploadInvalidImage, nil))
		return
	}

	entity, err := imageuploadservice.Save(c.Context(), userId, fileData, file.Filename, adminUpload)
	if err != nil {
		c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(
			component.MessageUploadSaveFailed,

			component.MessageParams{"error": err.Error()}))
		return
	}

	c.Status(http.StatusOK).JSON(component.SuccessDataCode(map[string]any{
		"url":             entity.GetAccessPath(),
		"filename":        file.Filename,
		"objectName":      entity.Name,
		"size":            len(fileData),
		"imageUploadMode": filestorage.ImageUploadMode(),
	}, component.MessageUploadSuccess, nil))
}

func isAllowedExtension(ext string, allowedExts []string) bool {
	for _, allowedExt := range allowedExts {
		if strings.ToLower(allowedExt) == ext {
			return true
		}
	}
	return false
}
