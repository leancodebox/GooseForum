// Package ftest constructs standalone Fiber contexts for controller tests.
package ftest

import (
	"io"
	"net"
	"net/http"
	"net/netip"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/valyala/fasthttp"
)

type Response struct{ ctx fiber.Ctx }

func (r Response) Header() http.Header { return r.ctx.GetRespHeaders() }
func (r Response) Result() *http.Response {
	return &http.Response{Header: r.Header(), StatusCode: r.ctx.Response().StatusCode()}
}
func (r Response) Body() []byte { return r.ctx.Response().Body() }

func (r Response) BodyString() string { return string(r.Body()) }

func New(req *http.Request) (fiber.Ctx, Response) {
	raw := new(fasthttp.RequestCtx)
	if req != nil {
		raw.Request.Header.SetMethod(req.Method)
		raw.Request.SetRequestURI(req.URL.RequestURI())
		raw.Request.SetHost(req.Host)
		for k, values := range req.Header {
			for _, v := range values {
				raw.Request.Header.Add(k, v)
			}
		}
		if req.Body != nil {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				panic(err)
			}
			raw.Request.SetBody(b)
		}
		if addr, err := netip.ParseAddrPort(req.RemoteAddr); err == nil {
			raw.SetRemoteAddr(net.TCPAddrFromAddrPort(addr))
		}
	}
	c := fiber.New(fiber.Config{StructValidator: webctx.BindingValidator{}}).AcquireCtx(raw)
	if req != nil {
		c.SetContext(req.Context())
	}
	return c, Response{c}
}
