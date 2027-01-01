package forum

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func TestBuildPagePaginationOmitsNextURLWhenExhausted(t *testing.T) {
	called := false
	got := buildPagePagination(3, false, func(page int) string {
		called = true
		return "?page=" + string(rune('0'+page))
	})
	if got.Page != 3 || got.NextPage != 0 || got.HasNext || got.NextURL != "" {
		t.Fatalf("pagination = %+v, want exhausted page with empty next URL", got)
	}
	if called {
		t.Fatal("next URL builder called for exhausted page")
	}
}

func TestBuildPagePaginationBuildsNextURLOnlyWhenAvailable(t *testing.T) {
	got := buildPagePagination(3, true, func(page int) string {
		return "/topics?page=" + string(rune('0'+page))
	})
	if got.Page != 3 || got.NextPage != 4 || !got.HasNext || got.NextURL != "/topics?page=4" {
		t.Fatalf("pagination = %+v, want page 4 URL", got)
	}
}

func TestTopicListPaginationLimit(t *testing.T) {
	next := func(page int) string { return buildHomePageURL("latest", page) }
	if got := buildTopicListPagination(9998, true, next); !got.HasNext || got.NextPage != 9999 || got.NextURL != "/?page=9999" {
		t.Fatalf("penultimate page: %+v", got)
	}
	if got := buildTopicListPagination(9999, true, next); got != (PaginationPayload{Page: 9999}) {
		t.Fatalf("last page: %+v", got)
	}
}

func TestTopicListPageRange(t *testing.T) {
	ensureForumTestAccessCategory(t, 997302)
	if err := dbconnect.Connect().AutoMigrate(&topicCategoryIndex.Entity{}); err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearTopicCategoryCache()
	t.Cleanup(hotdataserve.ClearTopicCategoryCache)
	r := fiber.New()
	r.Get("/", Home)
	r.Get("/c/:id", Category)
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/?page=9999", http.StatusOK},
		{"/c/997302?page=9999", http.StatusOK},
		{"/?page=10000", http.StatusNotFound},
		{"/?page=9999999999999999999999", http.StatusNotFound},
		{"/c/997302?page=10000", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("X-Goose-Page", "true")
		w := httptest.NewRecorder()
		adaptor.FiberApp(r)(w, req)
		if w.Code != tc.status {
			t.Errorf("%s: status %d, want %d", tc.path, w.Code, tc.status)
		}
	}
}
