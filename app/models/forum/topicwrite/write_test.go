package topicwrite

import (
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/postRevisions"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
)

func TestSaveTopicAndFirstPostIsAtomic(t *testing.T) {
	conn := openTopicWriteDB(t)
	if err := conn.Create(&posts.Entity{Id: 77, TopicId: 999, PostNo: 1}).Error; err != nil {
		t.Fatalf("create conflicting post: %v", err)
	}
	topic := &topics.Entity{Id: 10, Title: "atomic", UserId: 1, Status: 1}
	firstPost := &posts.Entity{Id: 77, UserId: 1, Content: "body"}
	err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{
		Topic:       topic,
		FirstPost:   firstPost,
		CategoryIDs: []uint64{3},
		Create:      true,
	})
	if err == nil {
		t.Fatal("conflicting post write error = nil")
	}
	var count int64
	if err := conn.Model(&topics.Entity{}).Where("id = ?", 10).Count(&count).Error; err != nil {
		t.Fatalf("count rolled back topic: %v", err)
	}
	if count != 0 {
		t.Fatalf("topic count after rollback = %d", count)
	}
}

func TestSaveTopicAndFirstPostPersistsBothCategoryRepresentations(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "consistent", UserId: 1, Status: 1, Posters: []topics.Poster{{UserID: 1}}}
	firstPost := &posts.Entity{UserId: 1, Content: "body"}
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{
		Topic:       topic,
		FirstPost:   firstPost,
		CategoryIDs: []uint64{3, 4},
		Create:      true,
	}); err != nil {
		t.Fatalf("saveTopicAndFirstPostWithDB: %v", err)
	}
	var stored topics.Entity
	if err := conn.First(&stored, topic.Id).Error; err != nil {
		t.Fatalf("load topic: %v", err)
	}
	if len(stored.CategoryIds) != 2 || stored.CategoryIds[0] != 3 || stored.CategoryIds[1] != 4 {
		t.Fatalf("stored category ids = %v", stored.CategoryIds)
	}
	var indexes []topicCategoryIndex.Entity
	if err := conn.Where("topic_id = ? AND effective = 1", topic.Id).Order("category_id ASC").Find(&indexes).Error; err != nil {
		t.Fatalf("load category indexes: %v", err)
	}
	if len(indexes) != 2 || indexes[0].CategoryId != 3 || indexes[1].CategoryId != 4 {
		t.Fatalf("stored category indexes = %#v", indexes)
	}
}

func TestTitleEditAndReviewKeepLatestExcerpt(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "original", UserId: 1, Status: 1, Excerpt: "local"}
	post := &posts.Entity{UserId: 1, Content: "body"}
	write := FirstPostWrite{Topic: topic, FirstPost: post, CategoryIDs: []uint64{3}, Create: true}
	save := func(want string) {
		t.Helper()
		if err := saveTopicAndFirstPostWithDB(conn, write); err != nil {
			t.Fatal(err)
		}
		var stored topics.Entity
		if err := conn.First(&stored, topic.Id).Error; err != nil || stored.Excerpt != want {
			t.Fatalf("excerpt = %q, want %q; err = %v", stored.Excerpt, want, err)
		}
	}
	save("local")
	if err := conn.Model(&topics.Entity{}).Where("id = ?", topic.Id).UpdateColumn("excerpt", "latest").Error; err != nil {
		t.Fatal(err)
	}
	write.Create = false
	topic.Title = "new title"
	save("latest")
	write.ReviewOnly = true
	topic.Excerpt = "local"
	save("latest")
	post.Content, topic.Excerpt = "replaced body", "replaced"
	save("replaced")
}

func TestSaveTopicAndFirstPostRecordsFirstPostRevision(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "editable", UserId: 1, Status: 1}
	firstPost := &posts.Entity{UserId: 1, Content: "before", SourceVersion: 1}
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{Topic: topic, FirstPost: firstPost, CategoryIDs: []uint64{3}, Create: true}); err != nil {
		t.Fatalf("create topic: %v", err)
	}
	expected := topic.ModerationVersion
	firstPost.Content, firstPost.SourceVersion = "after", 2
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{Topic: topic, FirstPost: firstPost, CategoryIDs: topic.CategoryIds, ExpectedVersion: &expected}); err != nil {
		t.Fatalf("edit first post: %v", err)
	}
	var revision postRevisions.Entity
	if err := conn.Where("post_id = ?", firstPost.Id).First(&revision).Error; err != nil {
		t.Fatalf("load first post revision: %v", err)
	}
	if revision.RevisionNo != 1 || revision.Content != "before" || revision.SourceVersion != 1 {
		t.Fatalf("revision = %+v, want previous first-post source", revision)
	}
}

func TestSaveTopicAndFirstPostRechecksRestrictedSelectionInTransaction(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "restricted mix", UserId: 1, Status: 1}
	firstPost := &posts.Entity{UserId: 1, Content: "body"}
	err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{
		Topic: topic, FirstPost: firstPost, CategoryIDs: []uint64{3, 5}, Create: true,
	})
	if !errors.Is(err, categoryGroupPermissions.ErrRestrictedCategorySingle) {
		t.Fatalf("restricted mixed write error = %v", err)
	}
	var topicCount, postCount, indexCount int64
	conn.Model(&topics.Entity{}).Count(&topicCount)
	conn.Model(&posts.Entity{}).Count(&postCount)
	conn.Model(&topicCategoryIndex.Entity{}).Count(&indexCount)
	if topicCount != 0 || postCount != 0 || indexCount != 0 {
		t.Fatalf("rejected write persisted topic=%d post=%d indexes=%d", topicCount, postCount, indexCount)
	}
}

func TestSaveTopicAndFirstPostCanonicalizesAndBoundsCategories(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "canonical", UserId: 1, Status: 1}
	firstPost := &posts.Entity{UserId: 1, Content: "body"}
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{
		Topic: topic, FirstPost: firstPost, CategoryIDs: []uint64{0, 3, 3, 4}, Create: true,
	}); err != nil {
		t.Fatalf("canonical category write: %v", err)
	}
	if len(topic.CategoryIds) != 2 || topic.CategoryIds[0] != 3 || topic.CategoryIds[1] != 4 || topic.MainCategoryId != 3 {
		t.Fatalf("canonical categories = %v main=%d", topic.CategoryIds, topic.MainCategoryId)
	}

	err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{
		Topic: &topics.Entity{Title: "too many"}, FirstPost: &posts.Entity{Content: "body"},
		CategoryIDs: []uint64{1, 2, 3, 4}, Create: true,
	})
	if !errors.Is(err, topicCategoryIndex.ErrTooManyCategories) {
		t.Fatalf("too many categories error = %v", err)
	}
}

func TestCategoryTopicCountsFollowTopicLifecycle(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "lifecycle", UserId: 1, Status: 0}
	firstPost := &posts.Entity{UserId: 1, Content: "body"}
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{
		Topic: topic, FirstPost: firstPost, CategoryIDs: []uint64{3}, Create: true,
	}); err != nil {
		t.Fatalf("create draft: %v", err)
	}
	assertCategoryTopicCount(t, conn, 3, 0)

	staleDraft := *topic
	if err := updateTopicStatusWithDB(conn, topic, 1); err != nil {
		t.Fatalf("publish topic: %v", err)
	}
	assertCategoryTopicCount(t, conn, 3, 1)
	if err := updateTopicStatusWithDB(conn, &staleDraft, 1); err != nil {
		t.Fatalf("repeat stale published status: %v", err)
	}
	assertCategoryTopicCount(t, conn, 3, 1)

	if err := saveTopicCategoriesWithDB(conn, topic, []uint64{4}); err != nil {
		t.Fatalf("move topic category: %v", err)
	}
	assertCategoryTopicCount(t, conn, 3, 0)
	assertCategoryTopicCount(t, conn, 4, 1)

	staleUnblocked := *topic
	if err := updateTopicProcessStatusWithDB(conn, topic, 1); err != nil {
		t.Fatalf("block topic: %v", err)
	}
	assertCategoryTopicCount(t, conn, 4, 0)
	if err := updateTopicProcessStatusWithDB(conn, &staleUnblocked, 1); err != nil {
		t.Fatalf("repeat stale blocked status: %v", err)
	}
	assertCategoryTopicCount(t, conn, 4, 0)
	if err := updateTopicProcessStatusWithDB(conn, topic, 0); err != nil {
		t.Fatalf("unblock topic: %v", err)
	}
	assertCategoryTopicCount(t, conn, 4, 1)

	// Search removal prepares a blocked copy before deletion; persisted state is
	// authoritative for deciding whether the category count must be decremented.
	topic.ProcessStatus = 1
	if err := deleteTopicWithDB(conn, topic); err != nil {
		t.Fatalf("delete topic: %v", err)
	}
	assertCategoryTopicCount(t, conn, 4, 0)
}

func assertCategoryTopicCount(t *testing.T, conn *gorm.DB, categoryID, want uint64) {
	t.Helper()
	var item category.Entity
	if err := conn.First(&item, categoryID).Error; err != nil {
		t.Fatalf("load category %d: %v", categoryID, err)
	}
	if item.TopicCount != want {
		t.Fatalf("category %d topic count = %d, want %d", categoryID, item.TopicCount, want)
	}
}

func openTopicWriteDB(t *testing.T) *gorm.DB {
	t.Helper()
	conn, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := conn.AutoMigrate(
		&accessGroups.Entity{}, &categoryGroupPermissions.Entity{},
		&topics.Entity{}, &posts.Entity{}, &solutions.Solution{}, &solutions.Answer{}, &postRevisions.Entity{}, &category.Entity{}, &topicCategoryIndex.Entity{},
	); err != nil {
		t.Fatalf("migrate topic write tables: %v", err)
	}
	everyoneKey := accessGroups.SystemKeyEveryone
	everyone := accessGroups.Entity{Id: 1, Name: "Everyone", SystemKey: &everyoneKey, JoinMode: accessGroups.JoinModeSystem, Status: accessGroups.StatusEnabled}
	if err := conn.Create(&everyone).Error; err != nil {
		t.Fatalf("create everyone group: %v", err)
	}
	if err := conn.Create(&[]category.Entity{{Id: 3, Name: "three"}, {Id: 4, Name: "four"}, {Id: 5, Name: "five"}}).Error; err != nil {
		t.Fatalf("create categories: %v", err)
	}
	for _, categoryID := range []uint64{3, 4} {
		grant := categoryGroupPermissions.Entity{
			CategoryId: categoryID, AccessGroupId: everyone.Id,
			PermissionLevel: categoryGroupPermissions.PermissionRead,
			Status:          categoryGroupPermissions.StatusEnabled,
		}
		if err := conn.Create(&grant).Error; err != nil {
			t.Fatalf("create public category grant: %v", err)
		}
	}
	return conn
}

func TestFirstPostEditSurvivesHistoryFailure(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := &topics.Entity{Title: "editable", UserId: 1, Status: 1}
	post := &posts.Entity{UserId: 1, Content: "before"}
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{Topic: topic, FirstPost: post, CategoryIDs: []uint64{3}, Create: true}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Migrator().DropTable(&postRevisions.Entity{}); err != nil {
		t.Fatal(err)
	}
	expected := topic.ModerationVersion
	post.Content = "after"
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{Topic: topic, FirstPost: post, CategoryIDs: []uint64{3}, ExpectedVersion: &expected}); err != nil {
		t.Fatal(err)
	}
	var stored posts.Entity
	if err := conn.First(&stored, post.Id).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Content != "after" {
		t.Fatalf("content=%q", stored.Content)
	}
}

func TestDiscussionStateSurvivesTopicSavesAndRejectsStaleReopen(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := topics.Entity{Status: 1, UserId: 7, MainCategoryId: 3}
	if err := conn.Create(&topic).Error; err != nil {
		t.Fatal(err)
	}
	change := func(snapshot topics.Entity, next topics.DiscussionState, want bool) {
		t.Helper()
		changed, err := topics.ChangeDiscussionWithDB(conn, snapshot, next)
		if err != nil || changed != want {
			t.Fatalf("state %d -> %d: changed=%v err=%v", snapshot.DiscussionState, next, changed, err)
		}
	}
	change(topic, topics.DiscussionClosedByAuthor, true)
	authorClosed := topic
	authorClosed.DiscussionState = topics.DiscussionClosedByAuthor
	change(authorClosed, topics.DiscussionClosedByManager, true)
	change(authorClosed, topics.DiscussionOpen, false)
	topic.Title = "Edited on an older page"
	if err := topics.SaveWithDB(conn, &topic); err != nil {
		t.Fatal(err)
	}
	if _, err := topics.ReservePostSequenceWithDB(conn, topic.Id); !errors.Is(err, topics.ErrDiscussionClosed) {
		t.Fatalf("stale save reopened topic: %v", err)
	}
	var stored topics.Entity
	if err := conn.First(&stored, topic.Id).Error; err != nil {
		t.Fatal(err)
	}
	if stored.PostSeq != 0 || stored.DiscussionState != topics.DiscussionClosedByManager {
		t.Fatalf("unexpected stored state %d, sequence %d", stored.DiscussionState, stored.PostSeq)
	}
}

func TestStaleStatusWritesIgnoreDeletedTopic(t *testing.T) {
	conn := openTopicWriteDB(t)
	topic := topics.Entity{UserId: 1, CategoryIds: []uint64{3}, MainCategoryId: 3}
	if err := conn.Create(&topic).Error; err != nil {
		t.Fatal(err)
	}
	if err := conn.Delete(&topics.Entity{}, topic.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err := updateTopicStatusWithDB(conn, &topic, 1); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("publish deleted topic: %v", err)
	}
	if err := updateTopicProcessStatusWithDB(conn, &topic, 1); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("block deleted topic: %v", err)
	}
	assertCategoryTopicCount(t, conn, 3, 0)
}

func TestCountFailureDoesNotFailCommittedTopic(t *testing.T) {
	conn := openTopicWriteDB(t)
	if err := conn.Exec("CREATE TRIGGER reject_counts BEFORE UPDATE OF topic_count ON category BEGIN SELECT RAISE(ABORT, 'counts unavailable'); END").Error; err != nil {
		t.Fatal(err)
	}
	topic := &topics.Entity{UserId: 1, Status: 1, Title: "count failure"}
	if err := saveTopicAndFirstPostWithDB(conn, FirstPostWrite{Topic: topic, FirstPost: &posts.Entity{UserId: 1, Content: "body"}, CategoryIDs: []uint64{3}, Create: true}); err != nil {
		t.Fatal(err)
	}
	if err := conn.First(&topics.Entity{}, topic.Id).Error; err != nil {
		t.Fatal(err)
	}
	assertCategoryTopicCount(t, conn, 3, 0)
}
