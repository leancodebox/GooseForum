package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/models/forum/fileUsage"
	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
	"github.com/leancodebox/GooseForum/app/models/forum/pointsRecord"
	"github.com/leancodebox/GooseForum/app/models/forum/postRevisions"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserAction"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserStat"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/userActivities"
	"github.com/leancodebox/GooseForum/app/models/forum/userBadges"
	"github.com/leancodebox/GooseForum/app/models/forum/userFollow"
	"github.com/leancodebox/GooseForum/app/models/forum/userPoints"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/datamigration"
	"gorm.io/gorm"
)

func setupTopicWriteTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	conn := dbconnect.Connect()
	err := conn.AutoMigrate(
		&accessGroups.Entity{},
		&accessGroupMembers.Entity{},
		&categoryGroupPermissions.Entity{},
		&users.EntityComplete{},
		&userStatistics.Entity{},
		&topics.Entity{},
		&posts.Entity{}, &solutions.Solution{}, &solutions.Answer{},
		&postRevisions.Entity{},
		&category.Entity{},
		&topicCategoryIndex.Entity{},
		&topicUserAction.Entity{},
		&topicUserStat.Entity{},
		&fileUsage.Entity{},
		&dailyStats.Entity{},
		&userActivities.Entity{},
		&userPoints.Entity{},
		&pointsRecord.Entity{},
		&userBadges.Entity{},
		&moderators.Entity{},
	)
	if err != nil {
		t.Fatalf("migrate topic write tables: %v", err)
	}
	ensureTopicWriteAccess(t, conn)
	return conn
}

func ensureTopicWriteAccess(t *testing.T, conn *gorm.DB) {
	t.Helper()
	result := datamigration.BackfillAccessControlDefaultsWithDB(conn)
	if result.Failed != 0 {
		t.Fatalf("backfill access control: %s", result.LastFailed)
	}
	accesscontrol.InvalidateSystemGroups()
	var groups []accessGroups.Entity
	if err := conn.Find(&groups).Error; err != nil {
		t.Fatalf("load access groups: %v", err)
	}
	for _, group := range groups {
		accesscontrol.InvalidateGroup(group.Id)
	}
}

func createTopicWriteUser(t *testing.T, conn *gorm.DB, id uint64, username string) {
	t.Helper()
	now := time.Now().Add(-time.Hour)
	if err := conn.Create(&users.EntityComplete{Id: id, Username: fmt.Sprintf("%s-%d", username, id), IsActivated: users.ActivationSuccess, CreatedAt: now}).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := conn.Create(&userStatistics.Entity{UserId: id}).Error; err != nil {
		t.Fatalf("create user statistics: %v", err)
	}
}

func TestWriteTopicCreatesTopicAndFirstPost(t *testing.T) {
	conn := setupTopicWriteTestDB(t)
	createTopicWriteUser(t, conn, 1001, "author")
	if err := conn.Create(&category.Entity{Id: 2001, Name: "General", Slug: "general"}).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	ensureTopicWriteAccess(t, conn)

	res := WriteTopic(component.BetterRequest[WriteTopicReq]{
		UserId: 1001,
		Params: WriteTopicReq{
			Title:       "Topic title",
			Content:     "Topic content with enough words",
			CategoryId:  []uint64{2001},
			TopicStatus: 1,
		},
	})
	topicID, ok := res.Data.Result.(uint64)
	if !ok || topicID == 0 {
		t.Fatalf("result = %#v, want topic id", res.Data.Result)
	}

	topic := topics.Get(topicID)
	if topic.Id == 0 || topic.Title != "Topic title" || topic.FirstPostId == 0 || topic.PostCount != 1 || topic.PostSeq != 1 {
		t.Fatalf("topic = %#v", topic)
	}
	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 || firstPost.TopicId != topicID || firstPost.PostNo != 1 || firstPost.Content != "Topic content with enough words" {
		t.Fatalf("first post = %#v", firstPost)
	}
	indexes := topicCategoryIndex.GetByTopicId(topicID)
	if len(indexes) != 1 || indexes[0].CategoryId != 2001 || indexes[0].Effective != 1 {
		t.Fatalf("category indexes = %#v", indexes)
	}
}

func TestCreatePostWritesPostAndTopicStats(t *testing.T) {
	conn := setupTopicWriteTestDB(t)
	createTopicWriteUser(t, conn, 1101, "author")
	createTopicWriteUser(t, conn, 1102, "replyer")
	if err := conn.Create(&category.Entity{Id: 3002, Name: "Replies", Slug: "replies"}).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	ensureTopicWriteAccess(t, conn)
	now := time.Now().Add(-time.Hour)
	topic := topics.Entity{Id: 3001, Title: "Topic", CategoryIds: []uint64{3002}, MainCategoryId: 3002, UserId: 1101, Status: 1, PostCount: 1, PostSeq: 1, CreatedAt: now, UpdatedAt: now}
	if err := conn.Create(&topic).Error; err != nil {
		t.Fatalf("create topic: %v", err)
	}
	firstPost := posts.Entity{Id: 3101, TopicId: topic.Id, PostNo: 1, UserId: 1101, Content: "first", CreatedAt: now, UpdatedAt: now}
	if err := conn.Create(&firstPost).Error; err != nil {
		t.Fatalf("create first post: %v", err)
	}
	if err := conn.Model(&topics.Entity{}).Where("id = ?", topic.Id).Update("first_post_id", firstPost.Id).Error; err != nil {
		t.Fatalf("set first post: %v", err)
	}
	if err := conn.Create(&topicCategoryIndex.Entity{TopicId: topic.Id, CategoryId: 3002, Effective: 1}).Error; err != nil {
		t.Fatalf("create topic category index: %v", err)
	}

	res := CreatePost(component.BetterRequest[CreatePostReq]{
		UserId: 1102,
		Params: CreatePostReq{
			TopicId:       topic.Id,
			Content:       "reply content with enough words",
			ReplyToPostId: firstPost.Id,
		},
	})
	payload, ok := res.Data.Result.(map[string]any)
	if !ok {
		t.Fatalf("result = %#v, want payload", res.Data.Result)
	}
	postID, ok := payload["id"].(uint64)
	if !ok || postID == 0 {
		t.Fatalf("reply payload = %#v", payload)
	}
	if got, ok := payload["postNo"].(uint64); !ok || got != 2 {
		t.Fatalf("reply payload postNo = %#v, want 2", payload)
	}
	post := posts.Get(postID)
	if post.Id == 0 || post.TopicId != topic.Id || post.PostNo != 2 || post.ReplyToPostId != firstPost.Id {
		t.Fatalf("post = %#v", post)
	}
	topic = topics.Get(topic.Id)
	if topic.PostCount != 2 || topic.ReplyCount != 1 || topic.PostSeq != 2 {
		t.Fatalf("topic stats = %#v", topic)
	}
}

func TestDeletePostLetsOwnerSoftDeleteTopicFromFirstPost(t *testing.T) {
	conn := setupTopicWriteTestDB(t)
	createTopicWriteUser(t, conn, 1151, "topic_owner")
	if err := conn.Create(&category.Entity{Id: 3152, Name: "Delete", Slug: "delete"}).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	ensureTopicWriteAccess(t, conn)
	now := time.Now().Add(-time.Hour)
	topic := topics.Entity{Id: 3151, Title: "Owned topic", CategoryIds: []uint64{3152}, MainCategoryId: 3152, UserId: 1151, Status: 1, PostCount: 1, PostSeq: 1, FirstPostId: 3161, CreatedAt: now, UpdatedAt: now}
	if err := conn.Create(&topic).Error; err != nil {
		t.Fatalf("create topic: %v", err)
	}
	if err := conn.Create(&posts.Entity{Id: 3161, TopicId: topic.Id, PostNo: 1, UserId: 1151, Content: "first", CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("create first post: %v", err)
	}
	if err := conn.Create(&topicCategoryIndex.Entity{TopicId: topic.Id, CategoryId: 3152, Effective: 1}).Error; err != nil {
		t.Fatalf("create topic category index: %v", err)
	}

	res := DeletePost(component.BetterRequest[DeletePostReq]{UserId: 1151, Params: DeletePostReq{PostId: 3161}})
	if res.Data.Code != 0 {
		t.Fatalf("delete response = %#v", res.Data)
	}
	if got := topics.Get(topic.Id); got.Id != 0 {
		t.Fatalf("public topic still exists: %#v", got)
	}
	if got := topics.GetForAdmin(topic.Id); got.Id != topic.Id || !got.DeletedAt.Valid {
		t.Fatalf("admin topic record = %#v", got)
	}
	if indexes := topicCategoryIndex.GetByTopicId(topic.Id); len(indexes) != 0 {
		t.Fatalf("active category indexes = %#v", indexes)
	}
}

func TestTopicActionsUseTopicUserAction(t *testing.T) {
	conn := setupTopicWriteTestDB(t)
	createTopicWriteUser(t, conn, 1201, "author")
	createTopicWriteUser(t, conn, 1202, "reader")
	if err := conn.Create(&category.Entity{Id: 4002, Name: "Actions", Slug: "actions"}).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	ensureTopicWriteAccess(t, conn)
	if err := conn.Create(&topics.Entity{Id: 4001, Title: "Topic", CategoryIds: []uint64{4002}, MainCategoryId: 4002, UserId: 1201, Status: 1}).Error; err != nil {
		t.Fatalf("create topic: %v", err)
	}
	if err := conn.Create(&topicCategoryIndex.Entity{TopicId: 4001, CategoryId: 4002, Effective: 1}).Error; err != nil {
		t.Fatalf("create topic category index: %v", err)
	}

	LikeTopic(component.BetterRequest[LikeTopicReq]{UserId: 1202, Params: LikeTopicReq{TopicId: 4001, Action: 1}})
	BookmarkTopic(component.BetterRequest[BookmarkTopicReq]{UserId: 1202, Params: BookmarkTopicReq{TopicId: 4001, Action: 1}})
	WatchTopic(component.BetterRequest[WatchTopicReq]{UserId: 1202, Params: WatchTopicReq{TopicId: 4001, Action: 1}})

	action := topicUserAction.GetByTopicId(uint64(1202), uint64(4001))
	if action.Id == 0 || action.LikedAt == nil || action.BookmarkedAt == nil || action.WatchedAt == nil {
		t.Fatalf("topic action = %#v", action)
	}
	topic := topics.Get(4001)
	if topic.LikeCount != 1 {
		t.Fatalf("like count = %d, want 1", topic.LikeCount)
	}
}

func TestFollowUserUpdatesRelationshipAndStatistics(t *testing.T) {
	conn := setupTopicWriteTestDB(t)
	createTopicWriteUser(t, conn, 4201, "follower")
	createTopicWriteUser(t, conn, 4202, "followed")
	if err := conn.AutoMigrate(&userFollow.Entity{}); err != nil {
		t.Fatalf("migrate user follow: %v", err)
	}

	res := FollowUser(component.BetterRequest[FollowUserReq]{
		UserId: 4201, Params: FollowUserReq{Id: 4202, Action: 1},
	})
	if res.Data.Code != component.SUCCESS {
		t.Fatalf("follow response = %#v", res.Data)
	}
	relation := userFollow.GetByUserId(uint64(4201), uint64(4202))
	if relation.Id == 0 || relation.Status != 1 {
		t.Fatalf("follow relationship = %#v", relation)
	}
	if got := userStatistics.Get(4201).FollowingCount; got != 1 {
		t.Fatalf("following count = %d, want 1", got)
	}
	if got := userStatistics.Get(4202).FollowerCount; got != 1 {
		t.Fatalf("follower count = %d, want 1", got)
	}
}

func TestTopicOwnershipIsCheckedBeforeCategoryAuthorization(t *testing.T) {
	conn := setupTopicWriteTestDB(t)
	createTopicWriteUser(t, conn, 4301, "owner")
	createTopicWriteUser(t, conn, 4302, "attacker")
	if err := conn.Create(&category.Entity{Id: 4303, Name: "Private", Slug: "private-owner-check"}).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	if err := conn.Create(&topics.Entity{Id: 4304, Title: "Private topic", CategoryIds: []uint64{4303}, MainCategoryId: 4303, UserId: 4301, Status: 0}).Error; err != nil {
		t.Fatalf("create topic: %v", err)
	}

	writeResponse := WriteTopic(component.BetterRequest[WriteTopicReq]{
		UserId: 4302,
		Params: WriteTopicReq{
			TopicId:     4304,
			Title:       "Attempted private topic edit",
			Content:     "This content is long enough for the configured validation rules.",
			CategoryId:  []uint64{4303},
			TopicStatus: 0,
		},
	})
	if writeResponse.Data.MessageCode != component.MessageTopicOwnerMismatch {
		t.Fatalf("write message code = %q, want %q", writeResponse.Data.MessageCode, component.MessageTopicOwnerMismatch)
	}

	statusResponse := UpdateTopicStatus(component.BetterRequest[TopicStatusReq]{
		UserId: 4302,
		Params: TopicStatusReq{TopicId: 4304, TopicStatus: 1},
	})
	if statusResponse.Data.MessageCode != component.MessageTopicOperationDenied {
		t.Fatalf("status message code = %q, want %q", statusResponse.Data.MessageCode, component.MessageTopicOperationDenied)
	}
}
