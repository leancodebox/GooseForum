package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/attachmentservice"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
)

func attachmentFailure(c fiber.Ctx, err error) {
	var oversized *http.MaxBytesError
	if errors.As(err, &oversized) {
		c.Status(http.StatusBadRequest).JSON(component.FailDataCode(component.MessageAttachmentTooLarge, nil))
		return
	}
	var p *trustlevelservice.PolicyError
	if errors.As(err, &p) {
		c.Status(p.Status).JSON(component.FailDataCode(component.MessageCode(p.Code), p.Params))
		return
	}
	c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
}
func AttachmentPolicy(c fiber.Ctx) {
	policy, err := attachmentservice.Policy(component.LoginUserId(c))
	if err != nil {
		attachmentFailure(c, err)
		return
	}
	c.Set("Cache-Control", "private, no-store")
	c.Status(200).JSON(component.SuccessDataCode(policy, component.MessageOperationSuccess, nil))
}
func UploadAttachment(c fiber.Ctx) {
	uploader, err := attachmentservice.NewUploader(component.LoginUserId(c))
	if err != nil {
		attachmentFailure(c, err)
		return
	}
	requestLimit := uploader.MaxFileSize() + 1024*1024
	reader, err := webctx.MultipartReader(c, requestLimit)
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			attachmentFailure(c, err)
			return
		}
		c.Status(400).JSON(component.FailDataCode(component.MessageUploadFileMissing, nil))
		return
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			var oversized *http.MaxBytesError
			if errors.As(err, &oversized) {
				attachmentFailure(c, err)
			} else {
				c.Status(400).JSON(component.FailDataCode(component.MessageUploadFileMissing, nil))
			}
			return
		}
		if part.FormName() != "file" {
			continue
		}
		// Use the raw filename: multipart.Part.FileName strips path components.
		_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil || disposition["filename"] == "" {
			c.Status(400).JSON(component.FailDataCode(component.MessageAttachmentInvalidFile, nil))
			return
		}
		result, err := uploader.Upload(c.Context(), disposition["filename"], part)
		if err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				c.Status(400).JSON(component.FailDataCode(component.MessageAttachmentInvalidFile, nil))
			} else {
				attachmentFailure(c, err)
			}
			return
		}
		c.Status(200).JSON(component.SuccessDataCode(result, component.MessageUploadSuccess, nil))
		return
	}
}
func DownloadAttachment(c fiber.Ctx) {
	c.Set("Cache-Control", "private, no-store")
	c.Set("Vary", "Cookie, Authorization")
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil {
		c.Status(404)
		return
	}
	e, obj, err := attachmentservice.Open(c.Context(), component.LoginUserId(c), id)
	if err != nil {
		c.Status(404)
		return
	}

	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": e.Filename}))
	c.Set("Content-Type", "application/octet-stream")
	c.SendStream(obj.Body, int(obj.Metadata.Size))
}
func CancelAttachment(c fiber.Ctx) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	if err != nil {
		c.Status(404)
		return
	}
	if err := attachmentservice.Cancel(c.Context(), component.LoginUserId(c), id); err != nil {
		c.Status(404)
		return
	}
	c.Status(200).JSON(component.SuccessDataCode(true, component.MessageOperationSuccess, nil))
}
