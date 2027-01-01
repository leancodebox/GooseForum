package webctx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

// LimitedBody leaves ownership of the stream with Fiber. Never call Body or a
// binder on the same request afterwards: a streamed body is consumed once.
func LimitedBody(c fiber.Ctx, limit int64) io.Reader {
	body := c.BodyStream()
	if body == nil {
		body = bytes.NewReader(c.Request().Body())
	}
	return http.MaxBytesReader(nil, io.NopCloser(body), limit)
}

// Body returns request-scoped bytes, avoiding a copy for buffered requests.
func Body(c fiber.Ctx, limit int64) ([]byte, error) {
	size := c.ContentLength()
	if int64(size) > limit {
		return nil, &http.MaxBytesError{Limit: limit}
	}
	if stream := c.BodyStream(); stream != nil {
		if size < 0 {
			return io.ReadAll(LimitedBody(c, limit))
		}
		// fasthttp also exposes small fixed-length requests as streams.
		data := make([]byte, size)
		_, err := io.ReadFull(stream, data)
		return data, err
	}
	data := c.Request().Body()
	if int64(len(data)) > limit {
		return nil, &http.MaxBytesError{Limit: limit}
	}
	return data, nil
}

func MultipartReader(c fiber.Ctx, limit int64) (*multipart.Reader, error) {
	if int64(c.ContentLength()) > limit {
		return nil, &http.MaxBytesError{Limit: limit}
	}
	typ, params, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
	if err != nil || typ != "multipart/form-data" {
		return nil, http.ErrNotMultipart
	}
	if params["boundary"] == "" {
		return nil, http.ErrMissingBoundary
	}
	return multipart.NewReader(LimitedBody(c, limit), params["boundary"]), nil
}

// ReadForm permits per-route wire and in-memory file limits independent of
// Fiber's global BodyLimit. The caller must defer form.RemoveAll on success.
func ReadForm(c fiber.Ctx, limit, memory int64) (*multipart.Form, error) {
	reader, err := MultipartReader(c, limit)
	if err != nil {
		return nil, err
	}
	return reader.ReadForm(memory)
}

// StrictJSON accepts one JSON value with no unknown object members.
func StrictJSON(c fiber.Ctx, limit int64, out any) error {
	if int64(c.ContentLength()) > limit {
		return &http.MaxBytesError{Limit: limit}
	}
	decoder := json.NewDecoder(LimitedBody(c, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		if err == nil {
			return errors.New("unexpected trailing JSON")
		}
		return err
	}
	return nil
}
