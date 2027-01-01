package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
)

func TestCategorySubscriptionBound(t *testing.T) {
	ids := make([]uint64, maxEventCategoryScopes+1)
	for i := range ids {
		ids[i] = uint64(i + 1)
	}
	base := []clientbroadcast.Scope{clientbroadcast.Site(), clientbroadcast.User(7)}
	exact := appendEventCategoryScopes(slices.Clone(base), slices.Values(ids[:maxEventCategoryScopes]))
	if len(exact) != 2+maxEventCategoryScopes || exact[len(exact)-1] != clientbroadcast.Category(ids[maxEventCategoryScopes-1]) {
		t.Fatal("bounded category subscriptions lost a scope")
	}
	broad := appendEventCategoryScopes(slices.Clone(base), slices.Values(ids))
	if !slices.Equal(broad, append(base, clientbroadcast.AllCategories())) {
		t.Fatal("large category scope retained individual subscriptions")
	}
}

func TestSiteEventsRejectsStaleViewer(t *testing.T) {
	router := fiber.New(fiber.Config{StructValidator: webctx.BindingValidator{}})
	router.Get("/events", func(c fiber.Ctx) {
		c.Locals("userId", uint64(7))
		(SiteEventsController{}).GetSiteEvents(c)
	})
	for _, path := range []string{"/events?viewerId=0", "/events?viewerId=8&notifications=false"} {
		response := httptest.NewRecorder()
		adaptor.FiberApp(router)(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusConflict || response.Body.Len() != 0 {
			t.Fatalf("%s: got status %d with body %q", path, response.Code, response.Body.String())
		}
	}
}
