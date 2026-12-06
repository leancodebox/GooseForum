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
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func TestSaveFriendLinksRejectsMessagePack(t *testing.T) {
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
	if err := pageConfig.SaveConfig(pageType, initial); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	const path = "/api/admin/save-friend-links"
	router.POST(path, UpButterReq(api.SaveFriendLinks))

	// MessagePack encoding of {"linksInfo":[{"name":"updated","links":[]}]}.
	const msgpack = "\x81\xa9linksInfo\x91\x82\xa4name\xa7updated\xa5links\x90"
	const jsonBody = `{"linksInfo":[{"name":"updated","links":[]}]}`
	for _, tc := range []struct {
		contentType string
		body        string
		wantStatus  int
		wantConfig  string
	}{
		{"application/msgpack", msgpack, http.StatusUnsupportedMediaType, initial},
		{"Application/X-MsgPack; version=1", msgpack, http.StatusUnsupportedMediaType, initial},
		{"application/json", jsonBody, http.StatusOK, `[{"name":"updated","links":[]}]`},
	} {
		t.Run(tc.contentType, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", response.Code, tc.wantStatus, response.Body)
			}
			if got := pageConfig.GetByPageType(pageType).Config; got != tc.wantConfig {
				t.Errorf("saved config = %s, want %s", got, tc.wantConfig)
			}
		})
	}
}
