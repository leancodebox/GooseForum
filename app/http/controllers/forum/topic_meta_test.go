package forum

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicUserAction"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/badgeservice"
	"github.com/leancodebox/GooseForum/app/service/datamigration"
)

func TestTopicMetaJSONLDIncludesForumRequiredFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	c.Request = httptest.NewRequest(http.MethodGet, "https://example.com/p/post/1", nil)

	meta := buildTopicMeta(c, page.TopicDetailPayload{
		ID:          1,
		Title:       "讨论标题",
		Description: "讨论描述",
		URL:         "/p/post/1",
		Author:      page.TopicAuthorPayload{ID: 12, Username: "author"},
		CreatedAt:   time.Now().Format(time.DateTime),
		UpdatedAt:   time.Now().Format(time.DateTime),
	})

	jsonLD, ok := meta.JSONLD.(vo.ArticleJSONLD)
	if !ok {
		t.Fatalf("expected ArticleJSONLD, got %T", meta.JSONLD)
	}
	if jsonLD.Text != "讨论描述" {
		t.Fatalf("expected text field to use precomputed topic description, got %q", jsonLD.Text)
	}
	if jsonLD.Type != "DiscussionForumPosting" {
		t.Fatalf("expected DiscussionForumPosting, got %q", jsonLD.Type)
	}
	if jsonLD.Author.Name == "" {
		t.Fatal("expected author name")
	}
}

func TestTopicMetaJSONLDIncludesImageForImageOnlyTopic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	c.Request = httptest.NewRequest(http.MethodGet, "https://example.com/p/post/440", nil)

	meta := buildTopicMeta(c, page.TopicDetailPayload{
		ID:            440,
		Title:         "叮叮叮～又得到一个徽章",
		Description:   "",
		URL:           "/p/post/440",
		FirstImageURL: "/file/badges/earned.webp",
		Author:        page.TopicAuthorPayload{ID: 1, Username: "abandon1a2b"},
		CreatedAt:     time.Now().Format(time.DateTime),
		UpdatedAt:     time.Now().Format(time.DateTime),
	})

	jsonLD, ok := meta.JSONLD.(vo.ArticleJSONLD)
	if !ok {
		t.Fatalf("expected ArticleJSONLD, got %T", meta.JSONLD)
	}
	expectedText := "阅读 叮叮叮～又得到一个徽章，参与 GooseForum 的社区讨论。"
	if jsonLD.Text != expectedText {
		t.Fatalf("expected image-only topic text fallback, got %q", jsonLD.Text)
	}
	if len(jsonLD.Image) != 1 || jsonLD.Image[0] != "http://localhost/file/badges/earned.webp" {
		t.Fatalf("expected absolute inline image URL, got %#v", jsonLD.Image)
	}
	if meta.OpenGraph == nil || meta.OpenGraph.Image != "http://localhost/file/badges/earned.webp" {
		t.Fatalf("expected OpenGraph image to use first inline image, got %#v", meta.OpenGraph)
	}
	if meta.Twitter == nil || meta.Twitter.Image != "http://localhost/file/badges/earned.webp" {
		t.Fatalf("expected Twitter image to use first inline image, got %#v", meta.Twitter)
	}
}

func TestTopicMetaJSONLDIncludesVisiblePostStreamComments(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	c.Request = httptest.NewRequest(http.MethodGet, "https://example.com/p/post/440", nil)

	meta := buildTopicMeta(c, page.TopicDetailPayload{
		ID:          440,
		Title:       "Topic with replies",
		Description: "Topic description",
		URL:         "/p/post/440",
		Author:      page.TopicAuthorPayload{ID: 1, Username: "author"},
		CreatedAt:   time.Now().Format(time.DateTime),
		UpdatedAt:   time.Now().Format(time.DateTime),
	}, []page.PostPayload{
		{ID: 100, PostNo: 1, Content: "first post", Author: page.TopicAuthorPayload{ID: 1, Username: "author"}, CreatedAt: "2026-07-08 10:00:00"},
		{ID: 101, PostNo: 2, Content: "reply body", Author: page.TopicAuthorPayload{ID: 2, Username: "replyer"}, CreatedAt: "2026-07-08 10:01:00"},
	})

	jsonLD, ok := meta.JSONLD.(vo.ArticleJSONLD)
	if !ok {
		t.Fatalf("expected ArticleJSONLD, got %T", meta.JSONLD)
	}
	if len(jsonLD.Comment) != 1 {
		t.Fatalf("comments len = %d, want 1", len(jsonLD.Comment))
	}
	if jsonLD.Comment[0].Text != "reply body" || jsonLD.Comment[0].Author.Name != "replyer" || jsonLD.Comment[0].URL != "http://localhost/p/post/440/2" {
		t.Fatalf("comment json-ld = %#v", jsonLD.Comment[0])
	}
}

func TestTopicMetaJSONLDLimitsPostStreamComments(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	c.Request = httptest.NewRequest(http.MethodGet, "https://example.com/p/post/440", nil)

	postStream := []page.PostPayload{{ID: 100, PostNo: 1, Content: "first post", Author: page.TopicAuthorPayload{ID: 1, Username: "author"}, CreatedAt: "2026-07-08 10:00:00"}}
	for i := range topicJSONLDCommentLimit + 3 {
		postStream = append(postStream, page.PostPayload{
			ID:        uint64(101 + i),
			PostNo:    uint64(2 + i),
			Content:   strings.Repeat("x", topicJSONLDCommentTextLimit+100),
			Author:    page.TopicAuthorPayload{ID: uint64(2 + i), Username: "replyer"},
			CreatedAt: "2026-07-08 10:01:00",
		})
	}

	meta := buildTopicMeta(c, page.TopicDetailPayload{
		ID:          440,
		Title:       "Topic with many replies",
		Description: "Topic description",
		URL:         "/p/post/440",
		Author:      page.TopicAuthorPayload{ID: 1, Username: "author"},
		CreatedAt:   time.Now().Format(time.DateTime),
		UpdatedAt:   time.Now().Format(time.DateTime),
	}, postStream)

	jsonLD, ok := meta.JSONLD.(vo.ArticleJSONLD)
	if !ok {
		t.Fatalf("expected ArticleJSONLD, got %T", meta.JSONLD)
	}
	if len(jsonLD.Comment) != topicJSONLDCommentLimit {
		t.Fatalf("comments len = %d, want %d", len(jsonLD.Comment), topicJSONLDCommentLimit)
	}
	if len([]rune(jsonLD.Comment[0].Text)) != topicJSONLDCommentTextLimit {
		t.Fatalf("comment text len = %d, want %d", len([]rune(jsonLD.Comment[0].Text)), topicJSONLDCommentTextLimit)
	}
}

func TestDraftTopicCanOnlyBeViewedByAuthor(t *testing.T) {
	draft := &topics.Entity{Id: 1, UserId: 10, Status: 0, ProcessStatus: 0}

	if !canViewTopic(draft, 10) {
		t.Fatal("expected draft author to view draft topic")
	}
	if canViewTopic(draft, 11) {
		t.Fatal("expected other users to be blocked from draft topic")
	}
	if canViewTopic(draft, 0) {
		t.Fatal("expected guests to be blocked from draft topic")
	}
}

func TestDraftTopicViewIsNotCounted(t *testing.T) {
	draft := &topics.Entity{Id: 1, UserId: 10, Status: 0, ProcessStatus: 0}
	published := &topics.Entity{Id: 2, UserId: 10, Status: 1, ProcessStatus: 0}
	blocked := &topics.Entity{Id: 3, UserId: 10, Status: 1, ProcessStatus: 1}

	if shouldCountTopicView(draft) {
		t.Fatal("expected draft topic views to be ignored")
	}
	if !shouldCountTopicView(published) {
		t.Fatal("expected published normal topic views to be counted")
	}
	if shouldCountTopicView(blocked) {
		t.Fatal("expected blocked topic views to be ignored")
	}
}

func TestBuildTopicDetailPropsReadsTopicPostTables(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&pageConfig.Entity{}, &topics.Entity{}, &posts.Entity{}, &category.Entity{}, &users.EntityComplete{}, &topicUserAction.Entity{}); err != nil {
		t.Fatalf("migrate topic detail tables: %v", err)
	}

	hotdataserve.GetPostingSettingsConfigCache()
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	firstPostEditedAt := now.Add(time.Minute)
	lastPostedAt := now.Add(2 * time.Minute)
	topicID := uint64(990010)
	firstPostID := uint64(990100)
	replyPostID := uint64(990101)
	secondReplyPostID := uint64(990102)
	authorID := uint64(990001)
	replyerID := uint64(990002)
	categoryID := uint64(990003)
	t.Cleanup(func() {
		conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
		conn.Unscoped().Delete(&topics.Entity{}, topicID)
		conn.Unscoped().Delete(&category.Entity{}, categoryID)
		conn.Unscoped().Delete(&users.EntityComplete{}, []uint64{authorID, replyerID})
		conn.Where("user_id = ? AND topic_id = ?", authorID, topicID).Delete(&topicUserAction.Entity{})
		hotdataserve.ClearCategoryCache()
	})
	conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
	conn.Unscoped().Delete(&topics.Entity{}, topicID)
	conn.Unscoped().Delete(&category.Entity{}, categoryID)
	conn.Unscoped().Delete(&users.EntityComplete{}, []uint64{authorID, replyerID})
	conn.Where("user_id = ? AND topic_id = ?", authorID, topicID).Delete(&topicUserAction.Entity{})
	conn.Create(&users.EntityComplete{Id: authorID, Username: "author"})
	conn.Create(&users.EntityComplete{Id: replyerID, Username: "replyer"})
	conn.Create(&category.Entity{Id: categoryID, Name: "General", Slug: "general"})
	hotdataserve.ClearCategoryCache()
	topic := topics.Entity{
		Id:             topicID,
		Title:          "topic title",
		Excerpt:        "topic excerpt",
		CategoryIds:    []uint64{categoryID},
		MainCategoryId: categoryID,
		UserId:         authorID,
		Status:         1,
		ProcessStatus:  0,
		ReplyCount:     2,
		PostSeq:        3,
		LastPostedAt:   &lastPostedAt,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	conn.Create(&topic)
	firstPost := posts.Entity{Id: firstPostID, TopicId: topicID, PostNo: 1, UserId: authorID, Content: "first", RenderedHTML: "<p>first</p>", RenderedVersion: 1, CreatedAt: now, UpdatedAt: firstPostEditedAt}
	conn.Create(&firstPost)
	topic.FirstPostId = firstPost.Id
	conn.Model(&topics.Entity{}).Where("id = ?", topicID).Update("first_post_id", firstPost.Id)
	conn.Create(&posts.Entity{Id: replyPostID, TopicId: topicID, PostNo: 2, UserId: replyerID, ReplyToPostId: firstPostID, Content: "reply", RenderedHTML: "<p>reply</p>", RenderedVersion: 1, CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)})
	conn.Create(&posts.Entity{Id: secondReplyPostID, TopicId: topicID, PostNo: 3, UserId: replyerID, ReplyToPostId: firstPostID, Content: "second reply", RenderedHTML: "<p>second reply</p>", RenderedVersion: 1, CreatedAt: lastPostedAt, UpdatedAt: lastPostedAt})
	conn.Create(&topicUserAction.Entity{UserId: authorID, TopicId: topicID, LikedAt: &now, WatchedAt: &now})

	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	c.Request = httptest.NewRequest(http.MethodGet, "/p/post/990010", nil)
	var props page.TopicDetailProps
	if total, qa := measureReads(t, "ordinary detail", func() { props = buildTopicDetailProps(c, &topic, loadTopicWindow(&topic, 0)) }); total > 2 || qa != 0 {
		t.Fatalf("ordinary detail: got %d SELECTs (%d on Q&A tables)", total, qa)
	}

	if props.Topic.ID != topicID || props.Topic.MaxPostNo != 3 {
		t.Fatalf("topic payload mismatch: %#v", props.Topic)
	}
	if props.Topic.UpdatedAt != firstPostEditedAt.Format(time.DateTime) || props.Topic.LastPostedAt != lastPostedAt.Format(time.DateTime) {
		t.Fatalf("topic timestamps: updatedAt = %q, lastPostedAt = %q", props.Topic.UpdatedAt, props.Topic.LastPostedAt)
	}
	if len(props.Topic.Categories) != 1 || props.Topic.Categories[0].Name != "General" {
		t.Fatalf("categories mismatch: %#v", props.Topic.Categories)
	}
	if len(props.PostStream.Posts) != 3 {
		t.Fatalf("post stream length = %d, want 3", len(props.PostStream.Posts))
	}
	if props.PostStream.Posts[0].ID != firstPostID || props.PostStream.Posts[0].PostNo != 1 || props.PostStream.Posts[0].RenderedContent != "<p>first</p>\n" {
		t.Fatalf("first post payload mismatch: %#v", props.PostStream.Posts[0])
	}
	if props.PostStream.Posts[1].ID != replyPostID || props.PostStream.Posts[1].PostNo != 2 {
		t.Fatalf("reply post payload mismatch: %#v", props.PostStream.Posts[1])
	}
	if props.PostStream.Posts[1].ReplyToPostID != firstPostID {
		t.Fatalf("reply post target id mismatch: %#v", props.PostStream.Posts[1])
	}
	if len(props.PostStream.ReplyTargets) != 1 || props.PostStream.ReplyTargets[0].ID != firstPostID || props.PostStream.ReplyTargets[0].PostNo != 1 || props.PostStream.ReplyTargets[0].RenderedContent != "<p>first</p>\n" || props.PostStream.ReplyTargets[0].Unavailable {
		t.Fatalf("reply targets mismatch: %#v", props.PostStream.ReplyTargets)
	}
	if props.PostStream.BeforePostNo != 1 || props.PostStream.AfterPostNo != 3 || props.PostStream.MaxPostNo != 3 {
		t.Fatalf("post stream cursor mismatch: %#v", props.PostStream)
	}

	// Loading an off-window reply must not add its author to participants.
	var relations postRelations
	if total, _ := measureReads(t, "off-window reply", func() {
		relations = loadPostRelations([]*posts.Entity{
			{Id: replyPostID, UserId: replyerID, ReplyToPostId: firstPostID},
			{Id: secondReplyPostID, UserId: replyerID, ReplyToPostId: firstPostID},
		}, 0)
	}); total != 2 || len(relations.authors) != 2 || len(relations.participants) != 1 || relations.participants[0] != replyerID {
		t.Fatalf("off-window author lookup: %d reads, %d authors, participants %v", total, len(relations.authors), relations.participants)
	}

	var anchoredProps page.TopicDetailProps
	if total, qa := measureReads(t, "ordinary anchored detail", func() { anchoredProps = buildTopicDetailProps(c, &topic, loadTopicWindow(&topic, 3)) }); total > 2 || qa != 0 {
		t.Fatalf("ordinary anchored detail: got %d SELECTs (%d on Q&A tables)", total, qa)
	}
	if anchoredProps.Topic.Author.ID != authorID || anchoredProps.Topic.Author.Username != "author" {
		t.Fatalf("anchored topic author mismatch: %#v", anchoredProps.Topic.Author)
	}
	if len(anchoredProps.PostStream.Posts) != 3 || anchoredProps.PostStream.BeforePostNo != 1 || anchoredProps.PostStream.AfterPostNo != 3 || anchoredProps.PostStream.AnchorPostID != secondReplyPostID || anchoredProps.PostStream.HasBefore || anchoredProps.PostStream.HasAfter {
		t.Fatalf("anchored post stream mismatch: %#v", anchoredProps.PostStream)
	}
	c.Set("userId", authorID)
	c.Set("authenticatedAccount", users.AccountState{Id: authorID, IsActivated: users.ActivationSuccess})
	if total, qa := measureReads(t, "ordinary author detail", func() { buildTopicDetailProps(c, &topic, loadTopicWindow(&topic, 0)) }); total > 3 || qa != 0 {
		t.Fatalf("ordinary author detail: got %d SELECTs (%d on Q&A tables)", total, qa)
	}
	if err := conn.AutoMigrate(&solutions.Solution{}, &solutions.Answer{}); err != nil {
		t.Fatal(err)
	}
	solution := solutions.Solution{TopicID: topic.Id}
	if err := conn.Create(&solution).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Where("solution_id = ?", solution.ID).Delete(&solutions.Answer{}); conn.Delete(&solution) })
	if err := conn.Create(&[]solutions.Answer{
		{SolutionID: solution.ID, PostID: replyPostID, AcceptedBy: authorID},
		{SolutionID: solution.ID, PostID: secondReplyPostID, AcceptedBy: authorID},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := conn.Model(&category.Entity{}).Where("id = ?", categoryID).Update("category_type", category.Question).Error; err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearCategoryCache()
	if total, qa := measureReads(t, "question anchored detail", func() { anchoredProps = buildTopicDetailProps(c, &topic, loadTopicWindow(&topic, 3)) }); total > 4 || qa != 1 {
		t.Fatalf("question detail used %d queries (%d answers)", total, qa)
	}
	if len(anchoredProps.Answers) != 2 || anchoredProps.Answers[1].PostNo != 3 || anchoredProps.Answers[0].PostNo != 2 || anchoredProps.Answers[0].Excerpt != "reply" {
		t.Fatalf("answer outside window missing: %+v", anchoredProps.Answers)
	}
	if err := conn.Model(&category.Entity{}).Where("id = ?", categoryID).Update("category_type", category.Discussion).Error; err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearCategoryCache()
	if _, qa := measureReads(t, "ordinary detail with retained answer", func() { props = buildTopicDetailProps(c, &topic, loadTopicWindow(&topic, 0)) }); qa != 0 || props.Topic.IsQuestion || len(props.Answers) != 0 || props.Permissions.CanManageAnswers {
		t.Fatalf("ordinary category exposed retained answer: reads=%d answers=%v", qa, props.Answers)
	}
}

func TestBuildReplyTargetPayloadHidesUnavailablePostMetadata(t *testing.T) {
	parent := &posts.Entity{Id: 2, TopicId: 1, PostNo: 3, UserId: 4, ProcessStatus: 1}
	target := buildReplyTargetPayload(
		1,
		parent.Id,
		map[uint64]*posts.Entity{parent.Id: parent},
		map[uint64]*users.TopicAuthor{parent.UserId: {Id: parent.UserId, Username: "hidden-author"}},
		map[uint64]*badgeservice.UserBadge{},
		false,
	)

	if !target.Unavailable || target.PostNo != 0 || target.Author.ID != 0 || target.RenderedContent != "" {
		t.Fatalf("hidden reply target leaked metadata: %#v", target)
	}
}

func TestPostWindowDefaultLoadsFromFirstPost(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&topics.Entity{}, &posts.Entity{}, &users.EntityComplete{}); err != nil {
		t.Fatalf("migrate reply window tables: %v", err)
	}

	now := time.Date(2026, 7, 7, 13, 0, 0, 0, time.UTC)
	categoryID := uint64(991000)
	ensureForumTestAccessCategory(t, categoryID)
	topicID := uint64(991010)
	firstPostID := uint64(991100)
	replyPostID := uint64(991101)
	userID := uint64(991001)
	t.Cleanup(func() {
		conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
		conn.Unscoped().Delete(&topics.Entity{}, topicID)
		conn.Unscoped().Delete(&users.EntityComplete{}, userID)
	})
	conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
	conn.Unscoped().Delete(&topics.Entity{}, topicID)
	conn.Unscoped().Delete(&users.EntityComplete{}, userID)
	conn.Create(&users.EntityComplete{Id: userID, Username: "author"})
	conn.Create(&topics.Entity{
		Id:             topicID,
		Title:          "topic",
		CategoryIds:    []uint64{categoryID},
		MainCategoryId: categoryID,
		UserId:         userID,
		Status:         1,
		ProcessStatus:  0,
		ReplyCount:     1,
		PostSeq:        2,
		FirstPostId:    firstPostID,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	conn.Create(&posts.Entity{Id: firstPostID, TopicId: topicID, PostNo: 1, UserId: userID, Content: "first", CreatedAt: now, UpdatedAt: now})
	conn.Create(&posts.Entity{Id: replyPostID, TopicId: topicID, PostNo: 2, UserId: userID, Content: "reply", CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)})

	res := PostWindow(component.BetterRequest[PostWindowReq]{
		Params: PostWindowReq{
			TopicID: topicID,
			Limit:   1,
		},
	})
	payload, ok := res.Data.Result.(page.PostWindowPayload)
	if !ok {
		t.Fatalf("result type = %T, want page.PostWindowPayload", res.Data.Result)
	}
	if len(payload.Posts) != 1 || payload.Posts[0].ID != firstPostID || payload.Posts[0].PostNo != 1 {
		t.Fatalf("posts = %#v, want default first post window", payload.Posts)
	}
	if payload.BeforePostNo != 1 || payload.AfterPostNo != 1 {
		t.Fatalf("cursor payload = %#v", payload)
	}
	if payload.Total != 2 || payload.MaxPostNo != 2 {
		t.Fatalf("stream totals = %#v", payload)
	}
}

func TestPostWindowAnchorPostNoCanLoadFirstPost(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&topics.Entity{}, &posts.Entity{}, &users.EntityComplete{}); err != nil {
		t.Fatalf("migrate post window tables: %v", err)
	}

	now := time.Date(2026, 7, 7, 14, 0, 0, 0, time.UTC)
	categoryID := uint64(993000)
	ensureForumTestAccessCategory(t, categoryID)
	topicID := uint64(993010)
	firstPostID := uint64(993100)
	replyPostID := uint64(993101)
	userID := uint64(993001)
	t.Cleanup(func() {
		conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
		conn.Unscoped().Delete(&topics.Entity{}, topicID)
		conn.Unscoped().Delete(&users.EntityComplete{}, userID)
	})
	conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
	conn.Unscoped().Delete(&topics.Entity{}, topicID)
	conn.Unscoped().Delete(&users.EntityComplete{}, userID)
	conn.Create(&users.EntityComplete{Id: userID, Username: "author"})
	conn.Create(&topics.Entity{
		Id:             topicID,
		Title:          "topic",
		CategoryIds:    []uint64{categoryID},
		MainCategoryId: categoryID,
		UserId:         userID,
		Status:         1,
		ReplyCount:     1,
		PostSeq:        2,
		FirstPostId:    firstPostID,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	conn.Create(&posts.Entity{Id: firstPostID, TopicId: topicID, PostNo: 1, UserId: userID, Content: "first", CreatedAt: now, UpdatedAt: now})
	conn.Create(&posts.Entity{Id: replyPostID, TopicId: topicID, PostNo: 2, UserId: userID, Content: "reply", CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)})

	res := PostWindow(component.BetterRequest[PostWindowReq]{
		Params: PostWindowReq{
			TopicID:      topicID,
			AnchorPostNo: 1,
			Limit:        20,
		},
	})
	payload, ok := res.Data.Result.(page.PostWindowPayload)
	if !ok {
		t.Fatalf("result type = %T, want page.PostWindowPayload", res.Data.Result)
	}
	if len(payload.Posts) != 2 || payload.Posts[0].PostNo != 1 || payload.Posts[1].PostNo != 2 {
		t.Fatalf("payload posts = %#v, want first post and reply", payload.Posts)
	}
	if payload.HasBefore {
		t.Fatalf("first post anchor should not have before window: %#v", payload)
	}
}

func TestPostWindowAnchorPostNoFallsForwardAcrossDeletedReplies(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&topics.Entity{}, &posts.Entity{}, &users.EntityComplete{}); err != nil {
		t.Fatalf("migrate reply window tables: %v", err)
	}

	now := time.Date(2026, 7, 7, 13, 0, 0, 0, time.UTC)
	categoryID := uint64(992000)
	ensureForumTestAccessCategory(t, categoryID)
	topicID := uint64(992010)
	firstPostID := uint64(992100)
	userID := uint64(992001)
	t.Cleanup(func() {
		conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
		conn.Unscoped().Delete(&topics.Entity{}, topicID)
		conn.Unscoped().Delete(&users.EntityComplete{}, userID)
	})
	conn.Unscoped().Where("topic_id = ?", topicID).Delete(&posts.Entity{})
	conn.Unscoped().Delete(&topics.Entity{}, topicID)
	conn.Unscoped().Delete(&users.EntityComplete{}, userID)
	conn.Create(&users.EntityComplete{Id: userID, Username: "author"})
	conn.Create(&topics.Entity{
		Id:             topicID,
		Title:          "topic",
		CategoryIds:    []uint64{categoryID},
		MainCategoryId: categoryID,
		UserId:         userID,
		Status:         1,
		ProcessStatus:  0,
		ReplyCount:     1,
		PostSeq:        4,
		FirstPostId:    firstPostID,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	conn.Create(&posts.Entity{Id: firstPostID, TopicId: topicID, PostNo: 1, UserId: userID, Content: "first", CreatedAt: now, UpdatedAt: now})
	conn.Create(&posts.Entity{Id: 992104, TopicId: topicID, PostNo: 4, UserId: userID, Content: "reply after deleted replies", CreatedAt: now.Add(time.Minute), UpdatedAt: now.Add(time.Minute)})

	res := PostWindow(component.BetterRequest[PostWindowReq]{
		Params: PostWindowReq{
			TopicID:      topicID,
			AnchorPostNo: 2,
			Limit:        20,
		},
	})
	payload, ok := res.Data.Result.(page.PostWindowPayload)
	if !ok {
		t.Fatalf("result type = %T, want page.PostWindowPayload", res.Data.Result)
	}
	if len(payload.Posts) != 2 || payload.Posts[0].PostNo != 1 || payload.Posts[1].PostNo != 4 || payload.BeforePostNo != 1 || payload.AfterPostNo != 4 || payload.MaxPostNo != 4 {
		t.Fatalf("payload = %#v, want first post plus nearest remaining post no 4", payload)
	}
}

func ensureForumTestAccessCategory(t testing.TB, categoryID uint64) {
	t.Helper()
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(
		&topics.Entity{},
		&accessGroups.Entity{},
		&accessGroupMembers.Entity{},
		&categoryGroupPermissions.Entity{},
		&category.Entity{},
	); err != nil {
		t.Fatalf("migrate access control test tables: %v", err)
	}
	conn.Delete(&categoryGroupPermissions.Entity{}, "category_id = ?", categoryID)
	conn.Delete(&category.Entity{}, categoryID)
	if err := conn.Create(&category.Entity{Id: categoryID, Name: "Access test"}).Error; err != nil {
		t.Fatalf("create access test category: %v", err)
	}
	result := datamigration.BackfillAccessControlDefaultsWithDB(conn)
	if result.Failed != 0 {
		t.Fatalf("backfill access defaults: %+v", result)
	}
	groups, err := accessGroups.GetBySystemKeys([]string{
		accessGroups.SystemKeyEveryone,
		accessGroups.SystemKeyRegistered,
	})
	if err != nil {
		t.Fatalf("load system access groups: %v", err)
	}
	accesscontrol.InvalidateSystemGroups()
	for _, group := range groups {
		accesscontrol.InvalidateGroup(group.Id)
	}
	t.Cleanup(func() {
		conn.Delete(&categoryGroupPermissions.Entity{}, "category_id = ?", categoryID)
		conn.Delete(&category.Entity{}, categoryID)
		for _, group := range groups {
			accesscontrol.InvalidateGroup(group.Id)
		}
	})
}

func TestReplyShareMetaUsesOnlyExactVisibleReply(t *testing.T) {
	stream := []page.PostPayload{
		{PostNo: 2, Content: "internal", IsHidden: true},
		{PostNo: 3, Content: "pending", ProcessStatus: 1},
		{PostNo: 5, Content: "**Useful** reply", Author: page.TopicAuthorPayload{Username: "alice"}},
	}
	for _, no := range []uint64{2, 3, 4, 5, 99} {
		meta := page.Meta{Canonical: "https://example.com/p/post/1", OpenGraph: &page.OpenGraphMeta{Title: "Topic"}, Twitter: &page.TwitterMeta{Title: "Topic"}}
		setReplyShareMeta(&meta, "en", "Topic", no, stream)
		if no != 5 {
			if meta.OpenGraph.Title != "Topic" || meta.Twitter.Title != "Topic" || meta.OpenGraph.Description != "" {
				t.Fatalf("unexpected preview for post %d: %+v", no, meta.OpenGraph)
			}
			continue
		}
		if meta.OpenGraph.URL != meta.Canonical+"/5" || meta.OpenGraph.Description != "Useful reply" || meta.OpenGraph.Title != "alice replied to “Topic”" ||
			meta.Twitter.Description != meta.OpenGraph.Description || meta.Twitter.Title != meta.OpenGraph.Title {
			t.Fatalf("unexpected reply preview: %+v / %+v", meta.OpenGraph, meta.Twitter)
		}
	}
}

func TestAnchoredTopicPostsFillsEdgesAndDeletedFloors(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&posts.Entity{}); err != nil {
		t.Fatal(err)
	}
	topic := topics.Entity{Id: 994512, PostSeq: 100}
	clear := func() { conn.Unscoped().Where("topic_id = ?", topic.Id).Delete(&posts.Entity{}) }
	clear()
	t.Cleanup(clear)
	rows := make([]posts.Entity, topic.PostSeq)
	for i := range rows {
		rows[i] = posts.Entity{TopicId: topic.Id, PostNo: uint64(i + 1)}
	}
	if err := conn.CreateInBatches(rows, 20).Error; err != nil {
		t.Fatal(err)
	}

	foreign := posts.Entity{TopicId: topic.Id + 1, PostNo: 1}
	if err := conn.Create(&foreign).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Unscoped().Delete(&foreign) })
	for _, id := range []uint64{0, foreign.Id} {
		topic.FirstPostId = id
		if first := loadTopicWindow(&topic, 50).first; first.Id != rows[0].Id {
			t.Fatalf("invalid first post reference %d returned post %d", id, first.Id)
		}
	}
	topic.FirstPostId = rows[0].Id
	for _, tc := range []struct {
		anchor uint64
		reads  int
	}{{0, 1}, {2, 1}, {50, 2}} {
		total, _ := measureReads(t, "topic window with first post", func() {
			w := loadTopicWindow(&topic, tc.anchor)
			if w.first.Id != topic.FirstPostId || (tc.reads == 1 && w.first != w.items[0]) {
				t.Fatalf("wrong opening post for anchor %d", tc.anchor)
			}
		})
		if total != tc.reads {
			t.Fatalf("anchor %d: got %d reads, want %d", tc.anchor, total, tc.reads)
		}
	}
	check := func(target, first, last uint64, hasBefore, hasAfter bool, queries int) {
		t.Helper()
		total, _ := measureReads(t, "anchored window", func() {
			items, before, after := anchoredTopicPosts(&topic, target, 20)
			if len(items) != 20 || items[0].PostNo != first || items[19].PostNo != last || before != hasBefore || after != hasAfter {
				t.Fatalf("target %d: got %d rows, before=%v after=%v; expected #%d–#%d", target, len(items), before, after, first, last)
			}
		})
		if total != queries {
			t.Fatalf("target %d: got %d SELECTs, want %d", target, total, queries)
		}
	}
	check(2, 1, 20, false, true, 1)
	check(50, 45, 64, true, true, 1)
	check(99, 81, 100, true, false, 1)
	check(100, 81, 100, true, false, 1)
	// The final two posts arrived after the topic metadata was read.
	topic.PostSeq = 98
	check(98, 81, 100, true, false, 1)
	topic.PostSeq = 60
	check(60, 55, 74, true, true, 1)
	topic.PostSeq = 100

	if err := conn.Where("topic_id = ? AND (post_no BETWEEN 44 AND 51 OR post_no >= 95)", topic.Id).Delete(&posts.Entity{}).Error; err != nil {
		t.Fatal(err)
	}
	check(50, 39, 66, true, true, 2)
	check(100, 75, 94, true, false, 2)
}
