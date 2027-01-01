package routes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/avatarframes"
	"github.com/leancodebox/GooseForum/app/models/forum/badgeStats"
	"github.com/leancodebox/GooseForum/app/models/forum/badges"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/userBadges"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func TestBadgeRecipientRoutesRequireSiteAndUserManagement(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&avatarframes.Frame{}, &badgeStats.Entity{}, &users.EntityComplete{}, &authsessions.Token{}, &authsessions.Log{}, &role.Entity{}, &rolePermissionRs.Entity{}, &pageConfig.Entity{}, &badges.Entity{}, &userBadges.Entity{}); err != nil {
		t.Fatal(err)
	}
	for _, code := range badgeservice.SystemCodes() {
		if err := badgeStats.EnsureWithDB(db, code); err != nil {
			t.Fatal(err)
		}
	}
	router := fiber.New()
	apiRoute(router, nil)
	badgeservice.InvalidateDefinitions()
	t.Cleanup(badgeservice.InvalidateDefinitions)
	for _, test := range []struct {
		name        string
		permissions []permission.Enum
		wantStatus  int
	}{
		{"site only", []permission.Enum{permission.SiteManager}, http.StatusForbidden},
		{"roles only", []permission.Enum{permission.RoleManager}, http.StatusForbidden},
		{"topics only", []permission.Enum{permission.TopicsManager}, http.StatusForbidden},
		{"users only", []permission.Enum{permission.UserManager}, http.StatusForbidden},
		{"site and users", []permission.Enum{permission.SiteManager, permission.UserManager}, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			roleEntity := role.Entity{RoleName: fmt.Sprintf("badge-http-%d", time.Now().UnixNano()), Effective: 1}
			if err := db.Create(&roleEntity).Error; err != nil {
				t.Fatal(err)
			}
			for _, p := range test.permissions {
				if err := db.Create(&rolePermissionRs.Entity{RoleId: roleEntity.Id, PermissionId: p.Id(), Effective: 1}).Error; err != nil {
					t.Fatal(err)
				}
			}
			permission.InvalidateRole(roleEntity.Id)
			user := users.EntityComplete{Username: roleEntity.RoleName, RoleId: roleEntity.Id, IsActivated: 1}
			if err := db.Create(&user).Error; err != nil {
				t.Fatal(err)
			}
			token := fmt.Sprintf("%043d", user.Id)
			hash := sha256.Sum256([]byte(token))
			session := authsessions.Token{UserId: user.Id, TokenHash: hex.EncodeToString(hash[:]), CreatedAt: time.Now(), LastSeenAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}
			if err := db.Create(&session).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				db.Where("role_id = ?", roleEntity.Id).Delete(&rolePermissionRs.Entity{})
				db.Delete(&roleEntity)
				db.Delete(&session)
				db.Unscoped().Delete(&user)
				permission.InvalidateRole(roleEntity.Id)
				userservice.InvalidateUserCaches(user.Id)
			})
			if test.name == "site only" || test.name == "users only" {
				name := roleEntity.RoleName
				svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect width="100" height="100"><animate attributeName="opacity" values="1;0;1" dur="2s"/></rect></svg>`
				payload, _ := json.Marshal(map[string]any{"name": name, "enabled": true, "svg": svg})
				save := httptest.NewRequest(http.MethodPost, "/api/admin/frame-save", strings.NewReader(string(payload)))
				save.Header.Set("Content-Type", "application/json")
				save.Header.Set("Authorization", "Bearer "+token)
				response := httptest.NewRecorder()
				adaptor.FiberApp(router)(response, save)
				if test.name == "users only" {
					if response.Code != http.StatusForbidden {
						t.Fatalf("SVG upload status=%d", response.Code)
					}
				} else {
					t.Cleanup(func() { db.Where("name = ?", name).Delete(&avatarframes.Frame{}) })
					var frame avatarframes.Frame
					if err := db.Where("name = ?", name).First(&frame).Error; err != nil || string(frame.SVGData) != svg {
						t.Fatalf("save: %s (%v)", response.Body.String(), err)
					}
					for _, suffix := range []string{"", "?motion"} {
						img := httptest.NewRecorder()
						adaptor.FiberApp(router)(img, httptest.NewRequest(http.MethodGet, frame.URL+suffix, nil))
						if img.Code != http.StatusOK || !strings.Contains(img.Header().Get("Content-Security-Policy"), "sandbox") || !strings.HasPrefix(img.Header().Get("Content-Type"), "image/svg+xml") || !strings.Contains(img.Body.String(), "<rect") || strings.Contains(img.Body.String(), "<animate") != (suffix != "") {
							t.Fatalf("svg %q: %s", suffix, img.Body.String())
						}
					}
				}
			}
			lookup := httptest.NewRequest(http.MethodPost, "/api/admin/user-lookup", strings.NewReader(fmt.Sprintf(`{"query":"%d","byId":true}`, user.Id)))
			lookup.Header.Set("Content-Type", "application/json")
			lookup.Header.Set("Authorization", "Bearer "+token)
			found := httptest.NewRecorder()
			adaptor.FiberApp(router)(found, lookup)
			if test.name == "site only" {
				if found.Code != http.StatusForbidden {
					t.Fatalf("lookup status=%d", found.Code)
				}
			} else {
				var result struct {
					Result []map[string]string `json:"result"`
				}
				if err := json.Unmarshal(found.Body.Bytes(), &result); err != nil || len(result.Result) != 1 || len(result.Result[0]) != 3 || result.Result[0]["username"] != user.Username {
					t.Fatalf("unexpected lookup %s", found.Body.String())
				}
			}
			for _, path := range []string{"/api/admin/badge-recipients", "/api/admin/badge-recipient-update", "/api/admin/frame-grant", "/api/admin/frame-history", "/api/admin/frame-recipients"} {
				// An invalid mutation body reaches validation only when both ACLs permit it.
				body := `{"code":"first_post","action":"invalid","reason":"test"}`
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+token)
				response := httptest.NewRecorder()
				adaptor.FiberApp(router)(response, req)
				if response.Code != test.wantStatus {
					t.Fatalf("%s status=%d body=%s", path, response.Code, response.Body.String())
				}
				if test.wantStatus == http.StatusForbidden {
					var result struct {
						MessageCode string `json:"messageCode"`
					}
					if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
						t.Fatal(err)
					}
					if result.MessageCode != "permission.denied" {
						t.Fatalf("unexpected denial: %s", response.Body.String())
					}
				}
			}
		})
	}
}
