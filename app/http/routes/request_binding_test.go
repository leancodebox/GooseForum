package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/api"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func TestLegacyPostBinding(t *testing.T) {
	type input struct {
		Name  string `json:"name" form:"name"`
		Count int    `json:"count" form:"count"`
	}
	for _, tc := range []struct {
		media, body string
		status      int
	}{
		{"application/json", "", 200},
		{"application/json", "   ", 400},
		{"application/json", `{"name":"ok","count":1}`, 200},
		{"application/json", `{"name":"partial","count":false}`, 400},
		{"application/json", `{"name":`, 400},
		{"application/x-www-form-urlencoded", "name=ok&count=1", 200},
		{"application/x-www-form-urlencoded", "name=partial&count=bad", 400},
	} {
		r := gin.New()
		called := false
		r.POST("/", UpButterReq(func(req component.BetterRequest[input]) component.Response {
			called = true
			return component.SuccessResponse(req.Params)
		}))
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		if tc.body == "" {
			req.Body = http.NoBody
		}
		req.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status || called != (tc.status == http.StatusOK) {
			t.Errorf("%s %q: status=%d called=%v", tc.media, tc.body, w.Code, called)
		}
	}
}

func checkConfigEnvelope[T any](t *testing.T, field string, _ func(component.BetterRequest[T]) component.Response) {
	t.Helper()
	r := gin.New()
	r.POST("/", UpFormReq(func(req component.BetterRequest[T]) component.Response {
		return component.SuccessResponse(nil)
	}))
	valid := `{"` + field + `":{}}`
	for _, body := range []string{"", "{}", `{"` + field + `":null}`, `{"` + field + `":false}`, `{"` + field + `":{}`, valid} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		want := http.StatusBadRequest
		if body == valid {
			want = http.StatusOK
		}
		if w.Code != want {
			t.Errorf("%T body %q: got %d, want %d", *new(T), body, w.Code, want)
		}
	}
}

func TestConfigEnvelopes(t *testing.T) {
	checkConfigEnvelope(t, "sponsorsInfo", api.SaveSponsors)
	checkConfigEnvelope(t, "settings", api.SaveSiteSettings)
	checkConfigEnvelope(t, "settings", api.SaveSiteChrome)
	checkConfigEnvelope(t, "settings", api.SaveSiteTheme)
	checkConfigEnvelope(t, "settings", api.SaveMailSettings)
	checkConfigEnvelope(t, "settings", api.SaveAnnouncement)
	checkConfigEnvelope(t, "settings", api.SavePostingSettings)
	checkConfigEnvelope(t, "settings", api.SaveHttpNotifySettings)
	checkConfigEnvelope(t, "settings", api.SaveOAuthSettings)
}

func TestSaveFriendLinksBinding(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	const pageType = pageConfig.FriendShipLinks
	previous := pageConfig.GetByPageType(pageType)
	t.Cleanup(func() {
		defer hotdataserve.PageConfigsChanged(context.Background())
		if previous.Id != 0 {
			if err := db.Save(&previous).Error; err != nil {
				t.Error(err)
			}
		} else if err := db.Where("page_type = ?", pageType).Delete(&pageConfig.Entity{}).Error; err != nil {
			t.Error(err)
		}
	})
	const initial = `[{"name":"original","links":[]}]`

	gin.SetMode(gin.TestMode)
	router := gin.New()
	const path = "/api/admin/save-friend-links"
	router.POST(path, UpFormReq(api.SaveFriendLinks))

	// MessagePack encoding of {"linksInfo":[{"name":"updated","links":[]}]}.
	const msgpack = "\x81\xa9linksInfo\x91\x82\xa4name\xa7updated\xa5links\x90"
	const jsonBody = `{"linksInfo":[{"name":"updated","links":[]}]}`
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
		wantConfig  string
	}{
		{"msgpack", "application/msgpack", msgpack, http.StatusUnsupportedMediaType, initial},
		{"x-msgpack", "Application/X-MsgPack; version=1", msgpack, http.StatusUnsupportedMediaType, initial},
		{"empty body", "application/json", "", http.StatusBadRequest, initial},
		{"truncated", "application/json", `{"linksInfo":[`, http.StatusBadRequest, initial},
		{"wrong type", "application/json", `{"linksInfo":[{"links":42}]}`, http.StatusBadRequest, initial},
		{"missing", "application/json", `{}`, http.StatusBadRequest, initial},
		{"null", "application/json", `{"linksInfo":null}`, http.StatusBadRequest, initial},
		{"clear", "application/json", `{"linksInfo":[]}`, http.StatusOK, "[]"},
		{"update", "application/json", jsonBody, http.StatusOK, `[{"name":"updated","links":[]}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := pageConfig.SaveConfig(pageType, initial); err != nil {
				t.Fatal(err)
			}
			if err := hotdataserve.PageConfigsChanged(t.Context()); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d, body = %s", response.Code, tc.wantStatus, response.Body)
			}
			if got := pageConfig.GetByPageType(pageType).Config; got != tc.wantConfig {
				t.Errorf("saved config = %s, want %s", got, tc.wantConfig)
			}
			if got, ok := hotdataserve.RawPageConfig(pageType); !ok || got != tc.wantConfig {
				t.Errorf("cached config = %s, want %s", got, tc.wantConfig)
			}
		})
	}
}
