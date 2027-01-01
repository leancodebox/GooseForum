package routes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/connect/db4fileconnect"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/markdown2html"
	"github.com/leancodebox/GooseForum/app/bundles/markdownext"
	"github.com/leancodebox/GooseForum/app/bundles/trustlevel"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/models/chat/imConversations"
	"github.com/leancodebox/GooseForum/app/models/chat/imUserChatConfigs"
	"github.com/leancodebox/GooseForum/app/models/chat/messages"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/models/forum/eventNotification"
	"github.com/leancodebox/GooseForum/app/models/forum/fileUsage"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pointsRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/postRevisions"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/reports"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserAction"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserStat"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"github.com/leancodebox/GooseForum/app/models/forum/trusthistory"
	"github.com/leancodebox/GooseForum/app/models/forum/userActivities"
	"github.com/leancodebox/GooseForum/app/models/forum/userBadges"
	"github.com/leancodebox/GooseForum/app/models/forum/userPoints"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/datamigration"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/notificationservice"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
	"gorm.io/gorm"
)

// Exercise the registered HTTP routes, including binding, session auth and ACLs.
func TestTrustHTTPContract(t *testing.T) {
	db := dbconnect.Connect()
	fileDB := db4fileconnect.Connect()
	if err := db.AutoMigrate(&eventNotification.Entity{}, &imUserChatConfigs.Entity{}); err != nil {
		t.Fatal(err)
	}
	if err := fileDB.AutoMigrate(&filedata.Entity{}); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&users.EntityComplete{}, &authsessions.Token{}, &authsessions.Log{}, &role.Entity{}, &rolePermissionRs.Entity{}, &pageConfig.Entity{}, &trusthistory.History{}, &accessGroups.Entity{}, &accessGroupMembers.Entity{}, &categoryGroupPermissions.Entity{}, &category.Entity{}, &topics.Entity{}, &posts.Entity{}, &postRevisions.Entity{}, &topicCategoryIndex.Entity{}, &moderators.Entity{}, &userStatistics.Entity{}, &dailyStats.Entity{}, &fileUsage.Entity{}, &topicUserStat.Entity{}, &topicUserAction.Entity{}, &userActivities.Entity{}, &userPoints.Entity{}, &pointsRecord.Entity{}, &userBadges.Entity{}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{pageConfig.TrustSettings, pageConfig.SecuritySettings, pageConfig.RegistrationAgreements} {
		old := pageConfig.GetByPageType(key)
		t.Cleanup(func() {
			if old.Id != 0 {
				_ = pageConfig.SaveConfig(key, old.Config)
			} else {
				db.Where("page_type = ?", key).Delete(&pageConfig.Entity{})
			}
			hotdataserve.ClearTrustSettingsCache()
			hotdataserve.ClearSecuritySettingsConfigCache()
			trustlevelservice.ClearReviewCache()
		})
	}
	if err := pageConfig.SaveConfig(pageConfig.SecuritySettings, `{"enableEmailVerification":false}`); err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearSecuritySettingsConfigCache()
	cfg := pageConfig.DefaultTrustSettings()
	save := func() {
		t.Helper()
		raw, _ := json.Marshal(cfg)
		if err := pageConfig.SaveConfig(pageConfig.TrustSettings, string(raw)); err != nil {
			t.Fatal(err)
		}
		hotdataserve.ClearTrustSettingsCache()
		trustlevelservice.ClearReviewCache()
	}
	save()
	adminRole := role.Entity{RoleName: "trust-http-admin", Effective: 1}
	if err := db.Create(&adminRole).Error; err != nil {
		t.Fatal(err)
	}
	grant := rolePermissionRs.Entity{RoleId: adminRole.Id, PermissionId: permission.Admin.Id(), Effective: 1}
	if err := db.Create(&grant).Error; err != nil {
		t.Fatal(err)
	}
	permission.InvalidateRole(adminRole.Id)
	t.Cleanup(func() {
		db.Unscoped().Delete(&grant)
		db.Unscoped().Delete(&adminRole)
		permission.InvalidateRole(adminRole.Id)
	})
	makeUser := func(name string, level trustlevel.Level, roleID uint64, locked bool) (users.EntityComplete, string) {
		t.Helper()
		u := users.EntityComplete{Username: name, UsernameLower: name, IsActivated: 1, TrustLevel: level, RoleId: roleID, TrustLevelLocked: locked, CreatedAt: time.Now().Add(-48 * time.Hour)}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&userStatistics.Entity{UserId: u.Id}).Error; err != nil {
			t.Fatal(err)
		}
		raw := fmt.Sprintf("%043d", u.Id)
		hash := sha256.Sum256([]byte(raw))
		session := authsessions.Token{UserId: u.Id, TokenHash: hex.EncodeToString(hash[:]), CreatedAt: time.Now(), LastSeenAt: time.Now(), ExpiresAt: time.Now().Add(30 * 24 * time.Hour)}
		if err := db.Create(&session).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			db.Where("user_id = ?", u.Id).Delete(&eventNotification.Entity{})
			db.Unscoped().Where("user_id = ?", u.Id).Delete(&posts.Entity{})
			db.Unscoped().Where("user_id = ?", u.Id).Delete(&topics.Entity{})
			db.Where("user_id = ?", u.Id).Delete(&trusthistory.History{})
			db.Where("user_id = ?", u.Id).Delete(&authsessions.Token{})
			db.Delete(&userStatistics.Entity{}, u.Id)
			db.Unscoped().Delete(&u)
			userservice.InvalidateUserCaches(u.Id)
		})
		return u, raw
	}
	admin, adminToken := makeUser("trust-http-admin", trustlevel.Core, adminRole.Id, true)
	user, token := makeUser("trust-http-user", trustlevel.Newcomer, 0, true)
	member, memberToken := makeUser("trust-http-member", trustlevel.Member, 0, true)
	cat := category.Entity{Name: "trust-http", Slug: "trust-http"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&cat) })
	if result := datamigration.BackfillAccessControlDefaultsWithDB(db); result.Failed != 0 {
		t.Fatal(result.LastFailed)
	}
	accesscontrol.InvalidateSystemGroups()
	var groups []accessGroups.Entity
	db.Find(&groups)
	for _, g := range groups {
		accesscontrol.InvalidateGroup(g.Id)
	}
	router := fiber.New()
	apiRoute(router, nil)
	for _, route := range router.GetRoutes(true) {
		if strings.HasPrefix(route.Path, "/api/forum/chat/") {
			count := 0
			for _, h := range route.Handlers {
				if reflect.ValueOf(h).Pointer() == reflect.ValueOf(middleware.SessionAuthCheck).Pointer() {
					count++
				}
			}
			if count != 1 {
				t.Errorf("%s: got %d session checks, want one", route.Path, count)
			}
		}
	}
	fileServer(router)
	request := func(t *testing.T, method, path, bearer string, body any, status int, message string) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		adaptor.FiberApp(router)(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: HTTP %d: %s", method, path, w.Code, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(w.Body.String(), err)
		}
		if message != "" && out["messageCode"] != message {
			t.Fatalf("%s %s: want %s, got %s", method, path, message, w.Body.String())
		}
		if message == "" && out["code"] != float64(0) {
			t.Fatalf("%s %s: %s", method, path, w.Body.String())
		}
		return out
	}
	t.Run("chat-session", func(t *testing.T) {
		if err := db.AutoMigrate(&imConversations.Entity{}, &imUserChatConfigs.Entity{}, &messages.Entity{}); err != nil {
			t.Fatal(err)
		}
		const path = "/api/forum/chat/"
		for _, action := range []string{"send", "messages", "mark-read"} {
			request(t, "POST", path+action, "", nil, 401, "auth.required")
		}
		result := request(t, "POST", path+"send", token, map[string]any{"peerId": member.Id, "content": "hello", "msgType": 1}, 200, "")["result"].(map[string]any)
		id := uint64(result["convId"].(float64))
		t.Cleanup(func() {
			db.Where("conv_id = ?", id).Delete(&messages.Entity{})
			db.Where("conv_id = ?", id).Delete(&imUserChatConfigs.Entity{})
			db.Delete(&imConversations.Entity{}, id)
			imUserChatConfigs.InvalidateConversationAccess(member.Id, id)
		})
		body := map[string]any{"convId": id}
		page := request(t, "POST", path+"messages", memberToken, body, 200, "")["result"].(map[string]any)
		if len(page["list"].([]any)) != 1 {
			t.Fatalf("messages = %v", page)
		}
		request(t, "POST", path+"mark-read", memberToken, body, 200, "")
	})
	t.Run("IP location is admin only", func(t *testing.T) {
		for _, endpoint := range []struct{ method, path string }{{"GET", "/api/admin/ip-location"}, {"POST", "/api/admin/ip-location"}, {"POST", "/api/admin/ip-location/preview"}, {"POST", "/api/admin/ip-location/test"}} {
			request(t, endpoint.method, endpoint.path, memberToken, nil, 403, "permission.denied")
		}
		request(t, "GET", "/api/admin/ip-location", adminToken, nil, 200, "")
	})
	t.Run("question-answers", func(t *testing.T) {
		if err := db.AutoMigrate(&solutions.Solution{}, &solutions.Answer{}, &moderationLog.Entity{}); err != nil {
			t.Fatal(err)
		}
		topic := topics.Entity{UserId: user.Id, Status: 1, MainCategoryId: cat.Id, CategoryIds: []uint64{cat.Id}}
		if err := db.Create(&topic).Error; err != nil {
			t.Fatal(err)
		}
		replies := []posts.Entity{{TopicId: topic.Id, PostNo: 1, UserId: user.Id}, {TopicId: topic.Id, PostNo: 2, UserId: member.Id, Content: "original answer"}, {TopicId: topic.Id, PostNo: 3, UserId: member.Id, Content: "replacement"}}
		if err := db.Create(&replies).Error; err != nil {
			t.Fatal(err)
		}
		change := func(actor, action string, target uint64, message string) {
			t.Helper()
			request(t, "POST", "/api/forum/topics/question", actor, map[string]any{"topicId": topic.Id, "action": action, "postId": target}, 200, message)
		}
		assertTimer := func(want int64) {
			t.Helper()
			var count int64
			if err := db.Model(&topictimers.Timer{}).Where("topic_id = ?", topic.Id).Count(&count).Error; err != nil || count != want {
				t.Fatalf("timers=%d want=%d err=%v", count, want, err)
			}
		}
		setType := func(kind category.Type) {
			request(t, "POST", "/api/admin/category-save", adminToken, map[string]any{"id": cat.Id, "category": cat.Name, "slug": cat.Slug, "categoryType": kind, "autoCloseDays": 3}, 200, "")
			if got := category.Get(cat.Id); got.CategoryType != kind {
				t.Fatalf("category type = %v", got.CategoryType)
			}
		}
		change(token, "accept", replies[1].Id, "permission.denied")
		setType(category.Question)
		change(token, "accept", replies[0].Id, "topic.notFound")
		change(memberToken, "accept", replies[1].Id, "permission.denied")
		change(token, "accept", replies[1].Id, "")
		change(token, "accept", replies[1].Id, "")
		var original solutions.Solution
		if err := db.Where("topic_id = ?", topic.Id).First(&original).Error; err != nil {
			t.Fatal(err)
		}
		assertTimer(1)
		request(t, "POST", "/api/admin/category-save", adminToken, map[string]any{"id": cat.Id, "category": cat.Name, "slug": cat.Slug}, 200, "")
		if saved := category.Get(cat.Id); saved.AutoCloseDays != 3 || !saved.IsQuestion() {
			t.Fatalf("omitted settings changed: %+v", saved)
		}
		assertTimer(1)
		change(adminToken, "accept", replies[2].Id, "")
		request(t, "POST", "/api/forum/moderation/topic-discussion", adminToken, map[string]any{"topicId": topic.Id, "action": "close"}, 200, "")
		request(t, "POST", "/api/forum/posts/update", memberToken, map[string]any{"postId": replies[2].Id, "content": "Changing this accepted answer should fail."}, 200, "topic.discussion.closed")
		if got := posts.Get(replies[2].Id); got.Content != replies[2].Content || got.ModerationVersion != replies[2].ModerationVersion {
			t.Fatalf("closed edit changed the answer: %+v", got)
		}
		change(token, "accept", replies[2].Id, "")
		assertTimer(0)
		var saved solutions.Answer
		if err := db.Where("post_id = ?", replies[2].Id).First(&saved).Error; err != nil || saved.AcceptedBy != admin.Id {
			t.Fatalf("retry changed accepter: %+v %v", saved, err)
		}
		assertAnswers := func(want ...uint64) {
			t.Helper()
			visible, err := solutions.VisibleWithDB(db, topic.Id)
			if err != nil || len(visible) != len(want) {
				t.Fatalf("answers: %+v, want %v, err=%v", visible, want, err)
			}
			solved, err := solutions.SolvedIDsWithDB(db, []uint64{topic.Id})
			if err != nil || solved[topic.Id] != (len(want) > 0) {
				t.Fatalf("solved flag for %v answers: %v, %v", want, solved, err)
			}
			for i, id := range want {
				if visible[i].PostID != id {
					t.Fatalf("answers: %+v, want %v", visible, want)
				}
			}
		}
		assertAnswers(replies[1].Id, replies[2].Id)
		other := topics.Entity{UserId: user.Id, Status: 1, MainCategoryId: cat.Id}
		if err := db.Create(&other).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(&other) })
		request(t, "POST", "/api/forum/topics/question", token, map[string]any{"topicId": other.Id, "action": "revoke", "postId": replies[1].Id}, 200, "")
		assertAnswers(replies[1].Id, replies[2].Id)
		change(token, "revoke", replies[1].Id, "")
		change(token, "revoke", replies[1].Id, "")
		assertAnswers(replies[2].Id)
		change(adminToken, "accept", replies[1].Id, "")
		if err := posts.UpdateProcessStatus(replies[1].Id, 1); err != nil {
			t.Fatal(err)
		}
		assertAnswers(replies[2].Id)
		var current solutions.Solution
		if err := db.Where("topic_id=?", topic.Id).First(&current).Error; err != nil || current.ID != original.ID || !current.CreatedAt.Equal(original.CreatedAt) {
			t.Fatalf("solution changed: %+v, %v", current, err)
		}
		change(token, "accept", replies[1].Id, "topic.notFound")
		request(t, "POST", "/api/admin/category-save", adminToken, map[string]any{"category": "Ordinary", "slug": "question-move-test", "categoryType": category.Discussion}, 200, "")
		var ordinary category.Entity
		if err := db.Where("slug = ?", "question-move-test").First(&ordinary).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Delete(&ordinary) })
		move := func(categories ...uint64) {
			t.Helper()
			request(t, "POST", "/api/admin/topics/categories-edit", adminToken, map[string]any{"topicId": topic.Id, "categoryId": categories}, 200, "")
		}
		request(t, "POST", "/api/forum/moderation/topic-discussion", adminToken, map[string]any{"topicId": topic.Id, "action": "reopen"}, 200, "")
		change(token, "accept", replies[2].Id, "")
		assertTimer(0)
		change(token, "revoke", replies[2].Id, "")
		change(token, "accept", replies[2].Id, "")
		assertTimer(1)
		move(ordinary.Id, cat.Id)
		assertTimer(0)
		change(adminToken, "revoke", replies[2].Id, "permission.denied")
		move(cat.Id, ordinary.Id)
		assertAnswers(replies[2].Id)
		setType(category.Discussion)
		change(token, "revoke", replies[2].Id, "permission.denied")
		setType(category.Question)
		change(token, "revoke", replies[2].Id, "")
		assertAnswers()
		change(token, "accept", replies[2].Id, "")
		assertTimer(1)
		request(t, "POST", "/api/admin/category-save", adminToken, map[string]any{"id": cat.Id, "category": cat.Name, "slug": cat.Slug, "autoCloseDays": 0}, 200, "")
		assertTimer(0)
		request(t, "POST", "/api/forum/moderation/topic-discussion", adminToken, map[string]any{"topicId": topic.Id, "action": "close"}, 200, "")
		setType(category.Discussion)
		if err := posts.DeleteEntity(&replies[2]); err != nil {
			t.Fatal(err)
		}
		var count int64
		if err := db.Model(&solutions.Solution{}).Where("topic_id = ?", topic.Id).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("deleted hidden answer: count=%d err=%v", count, err)
		}
		if topics.Get(topic.Id).DiscussionState != topics.DiscussionClosedByManager {
			t.Fatal("category change reopened the topic")
		}
	})
	t.Run("discussion-permissions-and-settings", func(t *testing.T) {
		if err := db.AutoMigrate(&moderationLog.Entity{}); err != nil {
			t.Fatal(err)
		}
		original := pageConfig.GetByPageType(pageConfig.PostingSettings)
		t.Cleanup(func() {
			if original.Id != 0 {
				_ = pageConfig.SaveConfig(pageConfig.PostingSettings, original.Config)
			} else {
				db.Where("page_type = ?", pageConfig.PostingSettings).Delete(&pageConfig.Entity{})
			}
			hotdataserve.ClearPostingSettingsConfigCache()
		})
		base, _ := json.Marshal(defaultconfig.GetDefaultPostingSettingsConfig())
		var settings map[string]any
		if err := json.Unmarshal(base, &settings); err != nil {
			t.Fatal(err)
		}
		delete(settings, "discussion")
		legacy, _ := json.Marshal(settings)
		if err := pageConfig.SaveConfig(pageConfig.PostingSettings, string(legacy)); err != nil {
			t.Fatal(err)
		}
		hotdataserve.ClearPostingSettingsConfigCache()
		auxiliary := category.Entity{Name: "discussion-auxiliary", Slug: "discussion-auxiliary"}
		if err := db.Create(&auxiliary).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Delete(&auxiliary) })
		grant := moderators.Entity{UserId: member.Id, ScopeType: moderators.ScopeCategory, ScopeId: auxiliary.Id, Status: moderators.StatusEnabled}
		if err := moderators.Save(&grant); err != nil {
			t.Fatal(err)
		}
		moderationservice.Invalidate()
		t.Cleanup(func() { moderators.Delete(&grant); moderationservice.Invalidate() })
		topic := topics.Entity{Status: 1, UserId: user.Id, MainCategoryId: cat.Id, CategoryIds: []uint64{cat.Id, auxiliary.Id}, PostSeq: 1}
		if err := db.Create(&topic).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			db.Where("subject_type = ? AND subject_id = ?", moderationLog.SubjectTopic, topic.Id).Delete(&moderationLog.Entity{})
		})
		change := func(actor, action, message string) {
			t.Helper()
			request(t, "POST", "/api/forum/moderation/topic-discussion", actor, map[string]any{"topicId": topic.Id, "action": action}, 200, message)
		}
		set := func(enabled bool) {
			settings["discussion"] = map[string]bool{"allowAuthorClose": enabled}
			request(t, "POST", "/api/admin/save-posting-settings", adminToken, map[string]any{"settings": settings}, 200, "")
		}
		change(token, "close", "permission.denied")
		const statusPath = "/api/admin/onebox-status"
		request(t, "GET", statusPath, "", nil, 401, "auth.required")
		request(t, "GET", statusPath, memberToken, nil, 403, "permission.denied")
		limits := pageConfig.DefaultOneboxLimits()
		settings["onebox"] = map[string]any{"limits": &limits}
		limits.GlobalPerMinute = 301
		request(t, "POST", "/api/admin/save-posting-settings", adminToken, map[string]any{"settings": settings}, 200, "common.request.invalidParams")
		limits.GlobalPerMinute = 42
		set(true)
		status := request(t, "GET", statusPath, adminToken, nil, 200, "")
		if status["result"].(map[string]any)["limit"] != float64(42) {
			t.Fatalf("status missing active limit: %v", status)
		}
		delete(settings, "onebox")
		delete(settings, "discussion")
		request(t, "POST", "/api/admin/save-posting-settings", adminToken, map[string]any{"settings": settings}, 200, "")
		if hotdataserve.GetOneboxLimits() != limits {
			t.Fatal("legacy settings update reset Onebox limits")
		}
		change(memberToken, "close", "permission.denied")
		change(token, "close", "")
		change(token, "reopen", "")
		change(token, "close", "")
		set(false)
		change(token, "reopen", "permission.denied")
		set(true)
		grant.ScopeId = cat.Id
		if err := moderators.Save(&grant); err != nil {
			t.Fatal(err)
		}
		moderationservice.Invalidate()
		change(memberToken, "takeOver", "")
		change(adminToken, "takeOver", "")
		change(token, "reopen", "permission.denied")
		request(t, "POST", "/api/forum/posts/create", adminToken, map[string]any{"topicId": topic.Id, "content": "This reply must be denied."}, 200, "topic.discussion.closed")
		if _, err := topics.ReservePostSequenceWithDB(db, topic.Id); !errors.Is(err, topics.ErrDiscussionClosed) {
			t.Fatalf("reserve after closure: %v", err)
		}
		stored := topics.GetSimple(topic.Id)
		if stored.PostSeq != 1 || stored.DiscussionState != topics.DiscussionClosedByManager || !stored.UpdatedAt.Equal(topic.UpdatedAt) {
			t.Fatalf("unexpected closed topic: %+v", stored)
		}
		change(adminToken, "reopen", "")
		var count int64
		db.Model(&moderationLog.Entity{}).Where("subject_type = ? AND subject_id = ?", moderationLog.SubjectTopic, topic.Id).Count(&count)
		if count != 5 {
			t.Fatalf("got %d transitions, want 5", count)
		}
	})
	t.Run("session-lookup-failure-is-not-logout", func(t *testing.T) {
		const name = "test:session-unavailable"
		if err := db.Callback().Query().Before("gorm:query").Register(name, func(tx *gorm.DB) {
			if tx.Statement.Table == "user_auth_tokens" {
				tx.AddError(errors.New("session database unavailable"))
			}
		}); err != nil {
			t.Fatal(err)
		}
		defer db.Callback().Query().Remove(name)
		for _, path := range []string{"/api/auth-sessions", "/api/forum/status", "/api/forum/events"} {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("Authorization", "Bearer "+memberToken)
			w := httptest.NewRecorder()
			adaptor.FiberApp(router)(w, req)
			if w.Code != http.StatusServiceUnavailable || w.Body.Len() != 0 || w.Header().Get("Set-Cookie") != "" {
				t.Errorf("%s: status=%d body=%s", path, w.Code, w.Body.String())
			}
		}
	})
	t.Run("shutdown-releases-event-polls", func(t *testing.T) {
		stopping := make(chan struct{})
		router := fiber.New()
		apiRoute(router, stopping)
		poll := func() <-chan int {
			done := make(chan int, 1)
			req := httptest.NewRequest(http.MethodGet, "/api/forum/events?moderationReports=false", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			go func() {
				recorder := httptest.NewRecorder()
				adaptor.FiberApp(router)(recorder, req)
				done <- recorder.Code
			}()
			return done
		}
		active := poll()
		select {
		case status := <-active:
			t.Fatalf("poll returned before shutdown: %d", status)
		case <-time.After(100 * time.Millisecond):
		}
		close(stopping)
		for _, done := range []<-chan int{active, poll()} {
			select {
			case status := <-done:
				if status != http.StatusServiceUnavailable {
					t.Fatalf("shutdown status: %d", status)
				}
			case <-time.After(time.Second):
				t.Fatal("poll did not exit on shutdown")
			}
		}
	})
	t.Run("scoped-report-broadcast", func(t *testing.T) {
		if err := db.AutoMigrate(&reports.Entity{}); err != nil {
			t.Fatal(err)
		}
		grant := moderators.Entity{UserId: member.Id, ScopeType: moderators.ScopeCategory, ScopeId: cat.Id, Status: moderators.StatusEnabled}
		if err := moderators.Save(&grant); err != nil {
			t.Fatal(err)
		}
		moderationservice.Invalidate()
		t.Cleanup(func() {
			if err := moderators.Delete(&grant); err != nil {
				t.Error(err)
			}
			moderationservice.Invalidate()
		})
		topic := topics.Entity{UserId: user.Id, Status: 1, MainCategoryId: cat.Id, CategoryIds: []uint64{cat.Id}}
		if err := db.Create(&topic).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(&topic) })
		idx := topicCategoryIndex.Entity{TopicId: topic.Id, CategoryId: cat.Id, Effective: 1}
		if err := db.Create(&idx).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Where("topic_id = ?", topic.Id).Delete(&idx); moderationservice.InvalidateTopic(topic.Id) })
		server := httptest.NewServer(adaptor.FiberApp(router))
		defer server.Close()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		poll := func(auth, known string) <-chan map[string]any {
			done := make(chan map[string]any, 1)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/forum/events?moderationReports="+known, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+auth)
			go func() {
				event, err := readPollEvent(server.Client(), req)
				if err != nil && ctx.Err() != nil {
					return
				}
				done <- event
			}()
			return done
		}
		position := request(t, "GET", "/api/forum/status", memberToken, nil, 200, "")["result"].(map[string]any)["reportCursor"].(string)
		authorized, ordinary := poll(memberToken, "false&reportCursor="+position), poll(token, "false&reportCursor=0")
		select {
		case <-authorized:
			t.Fatal("moderator returned before report")
		case <-time.After(100 * time.Millisecond):
		}
		report := reports.Entity{TargetType: reports.TargetTopic, TargetId: topic.Id, TopicId: topic.Id, ReporterId: user.Id, Reason: reports.ReasonSpam, Status: reports.StatusOpen}
		if err := db.Create(&report).Error; err != nil {
			t.Fatal(err)
		}
		defer db.Delete(&report)
		moderationservice.InvalidateTopic(topic.Id)
		select {
		case event := <-authorized:
			if event["type"] != "moderation.changed" || event["data"].(map[string]any)["moderationReports"] != true {
				t.Fatalf("wrong report event: %v", event)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing category moderator event")
		}
		select {
		case result := <-ordinary:
			t.Fatalf("ordinary viewer received %v", result)
		case <-time.After(100 * time.Millisecond):
		}
		// The dot stayed on while disconnected. A new report position still needs delivery.
		last := request(t, "GET", "/api/forum/status", memberToken, nil, 200, "")["result"].(map[string]any)["reportCursor"].(string)
		moderationservice.InvalidateTopic(topic.Id)
		select {
		case event := <-poll(memberToken, "true&reportCursor="+last):
			data := event["data"].(map[string]any)
			if data["moderationReports"] != true || data["reportCursor"] == last {
				t.Fatalf("missing report replay: %v", data)
			}
			last = data["reportCursor"].(string)
		case <-time.After(3 * time.Second):
			t.Fatal("missing report replay")
		}
		// A connection that previously saw the report must clear its dot after losing access.
		recheck := poll(memberToken, "true&reportCursor="+last)
		select {
		case result := <-recheck:
			t.Fatalf("unexpected change before revocation: %v", result)
		case <-time.After(100 * time.Millisecond):
		}
		// Simulate a revocation committed on another instance while this
		// instance still has the prior moderator snapshot.
		if !moderationservice.CanModerateAnyCategory(member.Id, []uint64{cat.Id}) {
			t.Fatal("expected a warm moderator grant on the receiving instance")
		}
		if err := moderators.Delete(&grant); err != nil {
			t.Fatal(err)
		}
		if !moderationservice.CanModerateAnyCategory(member.Id, []uint64{cat.Id}) {
			t.Fatal("test did not retain the receiving instance's stale grant")
		}
		moderationservice.InvalidateTopic(topic.Id)
		select {
		case event := <-recheck:
			if event["type"] != "moderation.changed" || event["data"].(map[string]any)["moderationReports"] != false {
				t.Fatalf("red dot remained after revocation: %v", event)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("revoked moderator did not reconcile on wake")
		}
		status := request(t, http.MethodGet, "/api/forum/status", memberToken, nil, 200, "")["result"].(map[string]any)
		if status["unread"].(map[string]any)["moderationReports"] != false {
			t.Fatal("initial snapshot exposed a report after revocation")
		}
	})
	t.Run("notification-dot-events", func(t *testing.T) {
		recipient, recipientToken := makeUser("event-recipient", trustlevel.Member, 0, true)
		read := func(auth, known string) map[string]any {
			req := httptest.NewRequest(http.MethodGet, "/api/forum/events?notifications="+known, nil)
			req.Header.Set("Authorization", "Bearer "+auth)
			w := httptest.NewRecorder()
			adaptor.FiberApp(router)(w, req)
			var messages []map[string]any
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &messages) != nil || len(messages) != 1 || (messages[0]["type"] != "status.snapshot" && messages[0]["type"] != "unread.changed") {
				t.Fatalf("invalid event response: %d %s", w.Code, w.Body.String())
			}
			return messages[0]["data"].(map[string]any)
		}
		checkDot := func(event map[string]any, want bool) {
			t.Helper()
			if event["channel"] != "me" || event["type"] != "notifications.changed" {
				t.Fatalf("unexpected event: %v", event)
			}
			data := event["data"].(map[string]any)
			if len(data) != 1 || data["notifications"] != want {
				t.Fatalf("unexpected notification dot: %v", data)
			}
		}
		server := httptest.NewServer(adaptor.FiberApp(router))
		defer server.Close()
		client := &http.Client{Timeout: 3 * time.Second}
		// Exercise a real outstanding HTTP request, including the cache hit
		// before the write and the cache invalidation before wake-up.
		checkWake := func(known bool, write func()) {
			t.Helper()
			publicMax, err := hotdataserve.PublicTopicMaxID()
			if err != nil {
				t.Fatal(err)
			}
			req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/forum/events?notifications=%t&publicMaxTopicId=%d", server.URL, known, publicMax), nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+recipientToken)
			response := make(chan map[string]any, 1)
			failed := make(chan error, 1)
			go func() {
				event, err := readPollEvent(client, req)
				if err != nil {
					failed <- err
					return
				}
				response <- event
			}()
			select {
			case <-response:
				t.Fatal("unchanged state returned before the write")
			case err := <-failed:
				t.Fatal(err)
			case <-time.After(150 * time.Millisecond):
			}
			write()
			select {
			case event := <-response:
				checkDot(event, !known)
			case err := <-failed:
				t.Fatal(err)
			}
		}
		checkWake(false, func() {
			if err := notificationservice.SendFollowNotification(recipient.Id, user.Id, user.Username); err != nil {
				t.Fatal(err)
			}
		})
		if guest := read("", "false"); guest["event"] != nil || guest["unread"] != nil {
			t.Fatalf("guest received personal status: %v", guest)
		}
		checkWake(true, func() {
			request(t, "POST", "/api/forum/notification/mark-all-read", recipientToken, map[string]any{}, 200, "")
		})

		// The previous poll has returned. Both mutations happen with no poll in flight.
		position := request(t, "GET", "/api/forum/status", recipientToken, nil, 200, "")["result"].(map[string]any)["unreadCursor"].(string)
		reconnect := func(known bool) {
			t.Helper()
			req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/forum/events?notifications=%t", server.URL, known), nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+recipientToken)
			event, err := readPollEvent(client, req)
			if err != nil {
				t.Fatal(err)
			}
			checkDot(event, !known)
		}
		if err := notificationservice.SendFollowNotification(recipient.Id, user.Id, user.Username); err != nil {
			t.Fatal(err)
		}
		reconnect(false)
		request(t, "POST", "/api/forum/notification/mark-all-read", recipientToken, map[string]any{}, 200, "")
		reconnect(true)
		for range 2 {
			data := read(recipientToken, "false&unreadCursor="+position)
			changes, ok := data["unreadChanges"].([]any)
			if !ok || len(changes) != 2 || data["unreadCursor"] != changes[1].(map[string]any)["id"] || data["unread"].(map[string]any)["notifications"] != false {
				t.Fatalf("missing replay after unchanged dot: %v", data)
			}
		}
	})
	t.Run("site-and-personal-cursors", func(t *testing.T) {
		base := request(t, "GET", "/api/forum/status", memberToken, nil, 200, "")["result"].(map[string]any)
		site := base["siteCursor"].(string)
		personal := base["unreadCursor"].(string)
		clientbroadcast.Record(clientbroadcast.Site(), clientbroadcast.PublicTopics)
		clientbroadcast.Record(clientbroadcast.Site(), clientbroadcast.PublicTopics)
		clientbroadcast.Record(clientbroadcast.User(member.Id), clientbroadcast.Messages)
		poll := func(token, cursor string) []map[string]any {
			t.Helper()
			req := httptest.NewRequest("GET", "/api/forum/events?siteCursor="+cursor+"&unreadCursor="+personal, nil)
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			adaptor.FiberApp(router)(w, req)
			var events []map[string]any
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &events) != nil {
				t.Fatal(w.Code, w.Body.String())
			}
			return events
		}
		guest := poll("", site)
		if len(guest) != 1 || guest[0]["type"] != "topics.publicMaxChanged" {
			t.Fatal(guest)
		}
		head := guest[0]["data"].(map[string]any)["siteCursor"]
		both := poll(memberToken, site)
		if head == nil || head == site || len(both) != 2 || both[0]["data"].(map[string]any)["siteCursor"] != head || both[1]["type"] != "unread.changed" {
			t.Fatal(both)
		}
		if reset := poll("", "expired"); len(reset) != 1 || reset[0]["type"] != "status.snapshot" || reset[0]["data"].(map[string]any)["siteCursor"] != head {
			t.Fatal(reset)
		}
	})
	checkWake := func(t *testing.T, revoke bool) {
		viewer, bearer := makeUser(fmt.Sprintf("wake-%t", revoke), trustlevel.Member, 0, true)
		base := request(t, "GET", "/api/forum/status", bearer, nil, 200, "")["result"].(map[string]any)
		path := fmt.Sprintf("/api/forum/events?siteCursor=%s&unreadCursor=%s&reportCursor=%s", base["siteCursor"], base["unreadCursor"], base["reportCursor"])
		var checks atomic.Int32
		ready := make(chan struct{})
		const name = "test:public-wake"
		if err := db.Callback().Query().After("gorm:query").Register(name, func(tx *gorm.DB) {
			if tx.Statement.Table == "moderators" && checks.Add(1) == 1 {
				close(ready)
			}
		}); err != nil {
			t.Fatal(err)
		}
		defer db.Callback().Query().Remove(name)
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		req := httptest.NewRequestWithContext(ctx, "GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+bearer)
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			adaptor.FiberApp(router)(w, req)
		}()
		select {
		case <-ready:
			// Allow the initial cursor checks to finish before broadcasting.
			time.Sleep(100 * time.Millisecond)
			if revoke {
				if err := authsessions.RevokeOtherTokens(ctx, viewer.Id, 0, time.Now()); err != nil {
					t.Error(err)
				}
				clientbroadcast.Record(clientbroadcast.User(viewer.Id), clientbroadcast.Messages)
			} else {
				clientbroadcast.Record(clientbroadcast.Site(), clientbroadcast.PublicTopics)
			}
		case <-ctx.Done():
		}
		<-done
		if revoke {
			if w.Code != http.StatusConflict || w.Body.Len() != 0 {
				t.Fatalf("revoked viewer: status=%d body=%s", w.Code, w.Body.String())
			}
			return
		}
		if checks.Load() != 1 || !strings.Contains(w.Body.String(), "topics.publicMaxChanged") {
			t.Fatalf("moderator checks=%d, response=%s", checks.Load(), w.Body.String())
		}
	}
	t.Run("public-wake-skips-viewer-queries", func(t *testing.T) { checkWake(t, false) })
	t.Run("private-wake-rejects-revoked-session", func(t *testing.T) { checkWake(t, true) })
	t.Run("unified-status-preserves-unread", func(t *testing.T) {
		unified := request(t, "GET", "/api/forum/status", memberToken, nil, 200, "")["result"].(map[string]any)
		if unified["deploymentId"] == "" || unified["deploymentId"] == nil {
			t.Fatal("missing deployment")
		}
		unread, ok := unified["unread"].(map[string]any)
		if !ok {
			t.Fatal("missing unread status")
		}
		for _, field := range []string{"notifications", "messages", "moderationReports"} {
			if _, ok := unread[field].(bool); !ok {
				t.Fatalf("invalid %s: %v", field, unread[field])
			}
		}
		if _, ok := unread["latestNotificationType"]; ok {
			t.Fatalf("unexpected latestNotificationType: %v", unread)
		}
	})
	t.Run("profile-cover-permission", func(t *testing.T) {
		request(t, "POST", "/api/set-user-profile-cover", token, map[string]any{"profileCoverUrl": "/cover.webp"}, 200, "permission.denied")
		request(t, "POST", "/api/set-user-profile-cover", memberToken, map[string]any{"profileCoverUrl": "/cover.webp"}, 200, "")
		cfg.LevelLimits[1].AllowProfileCover = false
		save()
		request(t, "POST", "/api/set-user-profile-cover", memberToken, map[string]any{"profileCoverUrl": "/other.webp"}, 200, "permission.denied")
		request(t, "POST", "/api/set-user-profile-cover", memberToken, map[string]any{"profileCoverUrl": ""}, 200, "")
		cfg.LevelLimits[1].AllowProfileCover = true
		save()
	})
	t.Run("authentication-and-admin-boundary", func(t *testing.T) {
		request(t, "GET", "/api/trust-level", "", nil, 401, "auth.required")
		for _, route := range []struct{ method, path string }{{"GET", "get-trust-settings"}, {"POST", "save-trust-settings"}, {"GET", "user-trust-level"}, {"POST", "set-user-trust-level"}, {"GET", "user-trust-level-history"}} {
			request(t, route.method, "/api/admin/"+route.path, token, map[string]any{}, 403, "permission.denied")
		}
	})
	t.Run("registration-agreement-management", func(t *testing.T) {
		doc := map[string]string{"title": "Updated terms", "body": "Updated text"}
		input := map[string]any{"locale": "en", "kind": "terms", "document": doc}
		request(t, "GET", "/api/admin/registration-agreements", token, nil, 403, "permission.denied")
		request(t, "POST", "/api/admin/save-registration-agreement", token, input, 403, "permission.denied")
		request(t, "POST", "/api/admin/agreement-preview", token, map[string]string{"content": "test"}, 403, "permission.denied")
		request(t, "POST", "/api/admin/save-registration-agreement", adminToken, input, 200, "")
		terms, lang := hotdataserve.RegistrationAgreement("terms", "en")
		if lang != "en" || terms.Title != doc["title"] || terms.Body != doc["body"] {
			t.Fatalf("registration agreement after save: %+v", terms)
		}
		settings := request(t, "GET", "/api/admin/site-settings", adminToken, nil, 200, "")["result"].(map[string]any)
		if _, exists := settings["agreements"]; exists {
			t.Fatal("agreements leaked into site settings")
		}
	})
	t.Run("markdown-preview-follows-published-renderers", func(t *testing.T) {
		source := "## 标题\n\n[Example](https://example.org)\n\n[gallery mode=\"grid\"]\n![Photo](/photo.png)\n[/gallery]\n\n$x^2$"
		input := map[string]any{"content": source, "sourceVersion": 1}
		request(t, "POST", "/api/markdown-preview", "", input, 401, "auth.required")
		request(t, "POST", "/api/admin/announcement-preview", token, input, 403, "permission.denied")
		for _, version := range []uint8{0, 1} {
			input["sourceVersion"] = version
			preview := request(t, "POST", "/api/markdown-preview", memberToken, input, 200, "")["result"]
			if want := markdown2html.PostMarkdownToHTMLVersion(source, version); preview != want {
				t.Fatalf("post preview for source version %d: got %q, want %q", version, preview, want)
			}
		}
		input["sourceVersion"] = 2
		request(t, "POST", "/api/markdown-preview", memberToken, input, 200, "common.request.invalidParams")
		preview := request(t, "POST", "/api/admin/announcement-preview", adminToken, input, 200, "")["result"]
		config := pageConfig.AnnouncementConfig{Enabled: true, Content: source}
		if want := config.GetHtmlContent(); preview != want {
			t.Fatalf("announcement preview: got %q, want %q", preview, want)
		}
	})
	t.Run("config-validation-and-removed-switch", func(t *testing.T) {
		raw, _ := json.Marshal(cfg)
		var value map[string]any
		_ = json.Unmarshal(raw, &value)
		value["autoPromotionEnabled"] = false
		request(t, "POST", "/api/admin/save-trust-settings", adminToken, map[string]any{"settings": value}, 200, "")
		out := request(t, "GET", "/api/admin/get-trust-settings", adminToken, nil, 200, "")["result"].(map[string]any)
		if _, ok := out["autoPromotionEnabled"]; ok {
			t.Fatal("retired switch leaked")
		}
		value["unknownPolicy"] = true
		request(t, "POST", "/api/admin/save-trust-settings", adminToken, map[string]any{"settings": value}, 200, "common.request.invalidParams")
		for _, invalid := range []func(*pageConfig.TrustConfig){
			func(c *pageConfig.TrustConfig) { c.LevelLimits[0].MaxDailyUploads = new(-1) },
			func(c *pageConfig.TrustConfig) { c.LevelLimits[0].MaxDailyTopics = new(-1) },
			func(c *pageConfig.TrustConfig) { c.LevelLimits[0].MaxDailyReplies = new(-1) },
			func(c *pageConfig.TrustConfig) { c.LevelLimits[0].MaxImagesPerPost = new(101) },
			func(c *pageConfig.TrustConfig) { c.RegistrationCooldown.MinPostAccountAgeMinutes = -1 },
			func(c *pageConfig.TrustConfig) { c.RegistrationCooldown.MinUploadAccountAgeMinutes = -1 },
			func(c *pageConfig.TrustConfig) { c.PromotionRules[0].MinTopicsVisited = 21 },
			func(c *pageConfig.TrustConfig) { c.PromotionRules[1] = c.PromotionRules[0] },
		} {
			bad := pageConfig.DefaultTrustSettings()
			invalid(&bad)
			request(t, "POST", "/api/admin/save-trust-settings", adminToken, map[string]any{"settings": bad}, 200, "common.request.invalidParams")
		}
		preserved := request(t, "GET", "/api/admin/get-trust-settings", adminToken, nil, 200, "")["result"].(map[string]any)
		if preserved["schemaVersion"] != float64(3) {
			t.Fatal("invalid save corrupted config")
		}
		for _, field := range []string{"maxDailyTopics", "maxDailyReplies", "maxDailyUploads", "maxImagesPerPost", "maxExternalLinksPerPost", "maxMentionsPerPost", "allowImageUpload"} {
			raw, _ := json.Marshal(pageConfig.DefaultTrustSettings())
			var bad map[string]any
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			limits := bad["levelLimits"].([]any)
			if field == "allowImageUpload" {
				limits[1].(map[string]any)[field] = false
			} else {
				limits[0].(map[string]any)[field] = nil
				limits[1].(map[string]any)[field] = 0
			}
			out := request(t, "POST", "/api/admin/save-trust-settings", adminToken, map[string]any{"settings": bad}, 200, "common.request.invalidParams")
			params := out["params"].(map[string]any)
			if params["field"] != field || params["lowerLevel"] != float64(0) || params["higherLevel"] != float64(100) {
				t.Fatalf("missing limit conflict details: %v", out)
			}
		}
		after := request(t, "GET", "/api/admin/get-trust-settings", adminToken, nil, 200, "")["result"]
		beforeJSON, _ := json.Marshal(preserved)
		afterJSON, _ := json.Marshal(after)
		if string(beforeJSON) != string(afterJSON) {
			t.Fatal("rejected order changed stored policy")
		}
	})
	write := func(t *testing.T, bearer string, id uint64, status int, content string, message string) map[string]any {
		return request(t, "POST", "/api/forum/topics/write", bearer, map[string]any{"sourceVersion": 1, "topicId": id, "topicStatus": status, "title": "HTTP trust topic", "content": content, "categoryId": []uint64{cat.Id}}, 200, message)
	}
	t.Run("content-limits-and-level-benefits", func(t *testing.T) {
		for _, content := range []string{"![a](/a.png) ![b](/b.png)", "[a](https://a.example) [b](https://b.example) [c](https://c.example)", markdownext.Canonical(admin.Id, admin.Username) + " " + markdownext.Canonical(user.Id, user.Username)} {
			cfg.LevelLimits[0].MaxMentionsPerPost = new(1)
			save()
			write(t, token, 0, 1, content, "trust.contentLimit")
		}
		write(t, memberToken, 0, 1, "![a](/a.png) ![b](/b.png)", "")
	})
	t.Run("draft-publish-cooldown-both-endpoints", func(t *testing.T) {
		cfg.LevelLimits[0].MaxDailyTopics = nil
		save()
		id := uint64(write(t, token, 0, 0, "Draft with enough content", "")["result"].(float64))
		second := uint64(write(t, token, 0, 0, "Second draft content", "")["result"].(float64))
		cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 4320
		save()
		write(t, token, id, 1, "Changed draft content", "topic.post.cooldown")
		request(t, "POST", "/api/forum/topics/status", token, map[string]any{"topicId": id, "topicStatus": 1}, 200, "topic.post.cooldown")
		if topics.Get(id).Status != 0 {
			t.Fatal("rejected publish changed draft")
		}
		write(t, token, 0, 1, "New topic blocked too", "topic.post.cooldown")
		cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 0
		cfg.LevelLimits[0].MaxDailyTopics = new(0)
		save()
		request(t, "POST", "/api/forum/topics/status", token, map[string]any{"topicId": id, "topicStatus": 1}, 200, "")
		write(t, token, second, 1, "Publish draft through write endpoint", "")
		write(t, token, 0, 1, "New topic exceeds quota", "trust.dailyTopics")
		write(t, token, id, 1, "Published edit allowed", "")
		cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 4320
		save()
		write(t, token, id, 1, "Published edit ignores age", "")
		cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 0
		cfg.LevelLimits[0].MaxDailyReplies = new(0)
		save()
		request(t, "POST", "/api/forum/posts/create", token, map[string]any{"topicId": id, "content": "Reply denied by zero quota"}, 200, "trust.dailyReplies")
		cfg.LevelLimits[0].MaxDailyReplies = nil
		cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 4320
		save()
		request(t, "POST", "/api/forum/posts/create", token, map[string]any{"topicId": id, "content": "Reply denied by account age"}, 200, "topic.post.cooldown")
		cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 0
		save()
		request(t, "POST", "/api/forum/posts/create", token, map[string]any{"topicId": id, "content": "Reply allowed with no quota"}, 200, "")
	})
	t.Run("upload-policy-and-role-avatar-boundaries", func(t *testing.T) {
		cfg.LevelLimits[0].AllowImageUpload = false
		save()
		request(t, "POST", "/file/img-upload", token, nil, 403, "permission.denied")
		request(t, "POST", "/file/img-upload/complete", token, map[string]any{"name": "pending-before-change"}, 403, "permission.denied")
		cfg.LevelLimits[0].AllowImageUpload = true
		cfg.RegistrationCooldown.MinUploadAccountAgeMinutes = 4320
		save()
		request(t, "POST", "/file/img-upload", token, nil, 400, "upload.cooldown")
		request(t, "POST", "/api/upload-avatar", token, nil, 200, "upload.cooldown")
		cfg.RegistrationCooldown.MinUploadAccountAgeMinutes = 0
		cfg.LevelLimits[0].MaxDailyUploads = new(0)
		save()
		request(t, "POST", "/file/img-upload", token, nil, 400, "upload.dailyLimit")
		cfg.LevelLimits[0].MaxDailyUploads = new(1)
		save()
		pending := filedata.Entity{Name: "trust-http-pending", UserId: user.Id, StorageStatus: filedata.StorageStatusPending}
		if err := fileDB.Create(&pending).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { fileDB.Delete(&pending) })
		request(t, "POST", "/file/img-upload", token, nil, 400, "upload.dailyLimit")
		cfg.RegistrationCooldown.MinUploadAccountAgeMinutes = 4320
		cfg.LevelLimits[3].MaxDailyUploads = new(0)
		save()
		// An admin role bypasses upload age/quota, reaching file validation.
		request(t, "POST", "/file/img-upload", adminToken, nil, 400, "upload.file.missing")
		request(t, "POST", "/api/upload-avatar", adminToken, nil, 200, "upload.cooldown")
	})
	t.Run("exact-limits-for-every-level", func(t *testing.T) {
		for i, d := range trustlevel.Definitions() {
			_, bearer := makeUser(fmt.Sprintf("trust-http-level-%d", d.Level), d.Level, 0, true)
			cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 4320
			save()
			write(t, bearer, 0, 1, "Shared cooldown applies before every level", "topic.post.cooldown")
			cfg.RegistrationCooldown.MinPostAccountAgeMinutes = 0
			cfg.LevelLimits[i].MaxDailyTopics = new(0)
			save()
			write(t, bearer, 0, 1, "Denied for this exact level", "trust.dailyTopics")
			cfg.LevelLimits[i].MaxDailyTopics = nil
			save()
			write(t, bearer, 0, 1, "Allowed without topic quota", "")
			request(t, "GET", "/api/admin/get-trust-settings", bearer, nil, 403, "permission.denied")
		}
	})
	t.Run("manual-level-lock-conflict-history", func(t *testing.T) {
		path := fmt.Sprintf("/api/admin/user-trust-level?userId=%d", user.Id)
		progress := request(t, "GET", path, adminToken, nil, 200, "")["result"].(map[string]any)
		change := map[string]any{"userId": user.Id, "level": 200, "locked": true, "expectedVersion": progress["version"], "reason": "HTTP tested promotion"}
		request(t, "POST", "/api/admin/set-user-trust-level", adminToken, change, 200, "")
		request(t, "POST", "/api/admin/set-user-trust-level", adminToken, change, 200, "trust.adjustmentFailed")
		current := request(t, "GET", "/api/trust-level", token, nil, 200, "")["result"].(map[string]any)
		if current["level"] != float64(200) || current["locked"] != true {
			t.Fatal(current)
		}
		change["level"] = 0
		change["expectedVersion"] = current["version"]
		request(t, "POST", "/api/admin/set-user-trust-level", adminToken, change, 200, "trust.adjustmentFailed")
		for _, level := range []int{-1, 101} {
			change["level"] = level
			request(t, "POST", "/api/admin/set-user-trust-level", adminToken, change, 200, "trust.adjustmentFailed")
		}
		change["level"] = 32768
		request(t, "POST", "/api/admin/set-user-trust-level", adminToken, change, 400, "common.request.parseFailed")
		history := request(t, "GET", fmt.Sprintf("/api/admin/user-trust-level-history?userId=%d", user.Id), adminToken, nil, 200, "")["result"].([]any)
		if len(history) != 1 {
			t.Fatalf("history=%v", history)
		}
		entry := history[0].(map[string]any)
		if entry["fromLevel"] != float64(0) || entry["toLevel"] != float64(200) {
			t.Fatalf("history levels=%v", entry)
		}
		notices := request(t, "GET", "/api/forum/notifications", token, nil, 200, "")["result"].(map[string]any)["items"].([]any)
		if len(notices) != 1 {
			t.Fatalf("promotion notices=%v", notices)
		}
		notice := notices[0].(map[string]any)
		body := notice["payload"].(map[string]any)
		if notice["eventType"] != "system" || body["templateKey"] != eventNotification.TemplateTrustPromotion || body["templateParams"].(map[string]any)["trustLevel"] != float64(200) {
			t.Fatalf("wrong promotion notice=%v", notice)
		}
		request(t, "POST", "/api/forum/notification/mark-read", token, map[string]any{"notificationId": notice["id"]}, 200, "")
		request(t, "POST", "/api/admin/set-user-trust-level", adminToken, map[string]any{"userId": user.Id, "level": 200, "locked": false, "expectedVersion": current["version"], "reason": "Unlock only"}, 200, "")
		var count int64
		if err := db.Model(&eventNotification.Entity{}).Where("user_id = ?", user.Id).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("lock change duplicated notice: count=%d err=%v", count, err)
		}
	})
	t.Run("restricted-account-cannot-write-or-promote", func(t *testing.T) {
		u, bearer := makeUser("trust-http-suspended", trustlevel.Newcomer, 0, false)
		if err := db.Model(&users.EntityComplete{}).Where("id = ?", u.Id).Updates(map[string]any{"restriction_status": users.RestrictionSuspended, "trust_visit_days": 2, "trust_topic_ids": "[1,2,3,4,5]"}).Error; err != nil {
			t.Fatal(err)
		}
		userservice.InvalidateUserCaches(u.Id)
		trustlevelservice.ClearReviewCache()
		out := request(t, "GET", "/api/trust-level", bearer, nil, 200, "")["result"].(map[string]any)
		if out["level"] != float64(0) {
			t.Fatal("suspended account promoted", out)
		}
		request(t, "POST", "/api/forum/topics/write", bearer, map[string]any{}, 403, "permission.userFrozen")
	})
	t.Run("level-groups-control-classification-not-admin-rights", func(t *testing.T) {
		key := "trust:200"
		group := accessGroups.Entity{Name: "HTTP regular group", SystemKey: &key, JoinMode: accessGroups.JoinModeSystem, Status: accessGroups.StatusEnabled}
		if err := db.Where("system_key = ?", key).FirstOrCreate(&group).Error; err != nil {
			t.Fatal(err)
		}
		private := category.Entity{Name: "HTTP regular category", Slug: "http-regular"}
		if err := db.Create(&private).Error; err != nil {
			t.Fatal(err)
		}
		grant := categoryGroupPermissions.Entity{CategoryId: private.Id, AccessGroupId: group.Id, PermissionLevel: categoryGroupPermissions.PermissionCreate, Status: categoryGroupPermissions.StatusEnabled}
		if err := db.Create(&grant).Error; err != nil {
			t.Fatal(err)
		}
		accesscontrol.InvalidateSystemGroups()
		accesscontrol.InvalidateGroup(group.Id)
		t.Cleanup(func() { db.Delete(&grant); db.Delete(&private); accesscontrol.InvalidateGroup(group.Id) })
		for _, level := range []trustlevel.Level{trustlevel.Newcomer, trustlevel.Member, trustlevel.Regular, trustlevel.Core} {
			_, bearer := makeUser(fmt.Sprintf("trust-http-acl-%d", level), level, 0, true)
			want := ""
			if level < trustlevel.Regular {
				want = "permission.denied"
			}
			request(t, "POST", "/api/forum/topics/write", bearer, map[string]any{"topicStatus": 1, "title": "Private category topic", "content": "Trust group authorization test", "categoryId": []uint64{private.Id}}, 200, want)
		}
	})
	t.Run("automatic-promotion-via-authenticated-request", func(t *testing.T) {
		u, bearer := makeUser("trust-http-auto", trustlevel.Newcomer, 0, false)
		if err := db.Model(&users.EntityComplete{}).Where("id = ?", u.Id).Updates(map[string]any{"trust_visit_days": 2, "trust_topic_ids": "[1,2,3,4,5]"}).Error; err != nil {
			t.Fatal(err)
		}
		trustlevelservice.ClearReviewCache()
		out := request(t, "GET", "/api/trust-level", bearer, nil, 200, "")["result"].(map[string]any)
		if out["level"] != float64(100) {
			t.Fatal(out)
		}
		if out["limits"].(map[string]any)["level"] != float64(100) || out["nextLimits"].(map[string]any)["level"] != float64(200) {
			t.Fatalf("missing capability comparison=%v", out)
		}
		for i := 0; i < 2; i++ {
			request(t, "GET", "/api/trust-level", bearer, nil, 200, "")
		}
		var count int64
		if err := db.Model(&eventNotification.Entity{}).Where("user_id = ?", u.Id).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("auto notice duplicate: count=%d err=%v", count, err)
		}
		if _, ok := out["autoPromotionEnabled"]; ok {
			t.Fatal("retired switch in progress")
		}
	})
}

func readPollEvent(client *http.Client, req *http.Request) (map[string]any, error) {
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	var events []map[string]any
	decodeErr := json.NewDecoder(res.Body).Decode(&events)
	if err := errors.Join(decodeErr, res.Body.Close()); err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK || len(events) != 1 {
		return nil, fmt.Errorf("poll status=%d events=%v", res.StatusCode, events)
	}
	return events[0], nil
}
