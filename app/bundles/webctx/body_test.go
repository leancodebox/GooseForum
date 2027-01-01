package webctx

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

func TestStrictJSON(t *testing.T) {
	app := fiber.New(fiber.Config{StreamRequestBody: true, Immutable: true})
	const valid = `{"id":7}`
	for _, stream := range []bool{true, false} {
		for _, body := range []string{valid, valid + " ", valid + "{}", `{"other":1}`, `{"id":`} {
			var raw fasthttp.RequestCtx
			if stream {
				raw.Request.SetBodyStream(strings.NewReader(body), -1)
			} else {
				raw.Request.SetBodyString(body)
			}
			c := app.AcquireCtx(&raw)
			var v struct {
				ID int `json:"id"`
			}
			limit := len(body)
			if body == valid+" " {
				limit--
			}
			err := StrictJSON(c, int64(limit), &v)
			app.ReleaseCtx(c)
			raw.Request.Reset()
			if (err == nil) != (body == valid) || err == nil && v.ID != 7 {
				t.Errorf("stream=%t %s: %v", stream, body, err)
			}
			var large *http.MaxBytesError
			if body == valid+" " && !errors.As(err, &large) {
				t.Errorf("missing size error: %v", err)
			}
		}
	}
}

func TestStreamedForm(t *testing.T) {
	var data bytes.Buffer
	writer := multipart.NewWriter(&data)
	file, err := writer.CreateFormFile("file", "test.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(file, strings.Repeat("x", 8192)); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{StreamRequestBody: true, BodyLimit: 1024})
	for _, limit := range []int{4096, data.Len()} {
		var raw fasthttp.RequestCtx
		raw.Request.Header.SetContentType(writer.FormDataContentType())
		raw.Request.SetBodyStream(bytes.NewReader(data.Bytes()), -1)
		c := app.AcquireCtx(&raw)
		form, err := ReadForm(c, int64(limit), 64)
		app.ReleaseCtx(c)
		raw.Request.Reset()
		if form != nil {
			defer form.RemoveAll()
		}
		if limit < data.Len() {
			var large *http.MaxBytesError
			if !errors.As(err, &large) {
				t.Fatalf("size limit: %v", err)
			}
		} else if err != nil || form.File["file"][0].Size != 8192 {
			t.Fatalf("file: %v", err)
		}
	}
}

func TestAuthCookie(t *testing.T) {
	app := fiber.New()
	c := app.AcquireCtx(new(fasthttp.RequestCtx))
	defer app.ReleaseCtx(c)
	const value = "a+b %/="
	for _, age := range []int{300, -1} {
		SetAuthCookie(c, "session", value, age, "/api", true)
		cookie, err := http.ParseSetCookie(c.GetRespHeader("Set-Cookie"))
		if err != nil {
			t.Fatal(err)
		}
		if cookie.MaxAge != age || cookie.Path != "/api" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
			t.Fatal(cookie)
		}
		c.Request().Header.SetCookie(cookie.Name, cookie.Value)
		if got := CookieValue(c, cookie.Name); got != value {
			t.Fatalf("cookie=%q", got)
		}
	}
}

func TestFixedBody(t *testing.T) {
	app := fiber.New(fiber.Config{StreamRequestBody: true})
	for _, tc := range []struct {
		size int
		want error
	}{{4, nil}, {5, io.ErrUnexpectedEOF}, {6, &http.MaxBytesError{Limit: 5}}} {
		var raw fasthttp.RequestCtx
		raw.Request.SetBodyStream(strings.NewReader("data"), tc.size)
		c := app.AcquireCtx(&raw)
		data, err := Body(c, 5)
		app.ReleaseCtx(c)
		raw.Request.Reset()
		if want, ok := tc.want.(*http.MaxBytesError); ok {
			var large *http.MaxBytesError
			if !errors.As(err, &large) || large.Limit != want.Limit {
				t.Fatalf("size limit: %v", err)
			}
		} else if !errors.Is(err, tc.want) || err == nil && string(data) != "data" {
			t.Errorf("size %d: %q %v", tc.size, data, err)
		}
	}
}
