package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

func TestStartupGateBlocksUntilComplete(t *testing.T) {
	gate := NewStartupGate()
	router := fiber.New()
	router.Use(gate.Handler)
	router.Get("/", func(c fiber.Ctx) { c.Status(http.StatusOK).SendString("ready") })

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	adaptor.FiberApp(router)(response, request)
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Cache-Control") != "no-store, no-cache, must-revalidate" || !strings.Contains(response.Body.String(), "class=\"signal\"") {
		t.Fatalf("pending response = %d %q", response.Code, response.Body.String())
	}

	gate.Complete()
	response = httptest.NewRecorder()
	adaptor.FiberApp(router)(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "ready" {
		t.Fatalf("ready response = %d %q", response.Code, response.Body.String())
	}
}

func TestStartupGateRemainsPendingUntilComplete(t *testing.T) {
	gate := NewStartupGate()
	router := fiber.New()
	router.Use(gate.Handler)
	router.Get("/", func(c fiber.Ctx) { c.Status(http.StatusOK).SendString("ready") })
	response := httptest.NewRecorder()
	adaptor.FiberApp(router)(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "class=\"signal\"") {
		t.Fatalf("pending response = %d %q", response.Code, response.Body.String())
	}
}
