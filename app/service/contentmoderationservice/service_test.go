package contentmoderationservice

import (
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/sensitivewordservice"
)

func TestReviewPreservesDraftAndChecksEdits(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}, &sensitiveWord.Entity{}); err != nil {
		t.Fatal(err)
	}
	if err := pageConfig.SaveConfig(pageConfig.SensitiveWordSettings, `{"enabled":true}`); err != nil {
		t.Fatal(err)
	}
	hotdataserve.PageConfigsChanged(t.Context())
	for _, word := range []sensitiveWord.Entity{{Word: "forbidden", Action: "reject", Enabled: true}, {Word: "replace-me", Action: "replace", Replacement: "safe", Enabled: true}} {
		w := word
		if err := sensitiveWord.Save(&w); err != nil {
			t.Fatal(err)
		}
	}
	sensitivewordservice.Refresh()
	topic := topics.Entity{Title: "draft", Status: 0}
	post := posts.Entity{Content: "forbidden"}
	ReviewTopic(t.Context(), &topic, &post)
	if topic.Status != 0 || topic.ModerationStatus != "none" {
		t.Fatalf("draft changed: %+v", topic)
	}
	topic.Status = 1
	ReviewTopic(t.Context(), &topic, &post)
	if topic.Status != 0 || topic.ModerationStatus != "rejected" {
		t.Fatal("publication bypassed rejection")
	}
	topic.Status = 1
	post.Content = "replace-me"
	ReviewTopic(t.Context(), &topic, &post)
	if topic.Status != 1 || post.Content != "safe" || !strings.Contains(post.RenderedHTML, "safe") || topic.Excerpt != "safe" {
		t.Fatal("replacement projections not updated")
	}
	version := topic.ModerationVersion
	topic.Title = "forbidden"
	ReviewTopic(t.Context(), &topic, &post)
	if topic.Status != 0 || topic.ModerationVersion != version+1 {
		t.Fatal("edit bypassed review")
	}
	reply := posts.Entity{Content: "forbidden"}
	ReviewPost(t.Context(), &reply)
	if reply.ProcessStatus != 1 || reply.PublishedAt != nil {
		t.Fatal("reply not hidden")
	}
	reply.Content = "safe"
	ReviewPost(t.Context(), &reply)
	if reply.ProcessStatus != 0 {
		t.Fatal("corrected reply remains hidden")
	}
	publishedAt := reply.PublishedAt
	if publishedAt == nil {
		t.Fatal("first publication not recorded")
	}
	reply.Content = "forbidden"
	ReviewPost(t.Context(), &reply)
	reply.Content = "safe"
	ReviewPost(t.Context(), &reply)
	if reply.PublishedAt != publishedAt {
		t.Fatal("restoration reset first publication")
	}
	reply.ProcessStatus = 1
	ReviewPost(t.Context(), &reply)
	if reply.ProcessStatus != 1 {
		t.Fatal("manual block cleared")
	}
}

func TestTopicImageProjectionUsesSourceVersion(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	content := "[future]\n\n![hidden](/file/img/hidden.webp)\n\n[/future]\n\n![visible](/file/img/visible.webp)"
	for _, project := range []func(*topics.Entity, *posts.Entity){PrepareTopic, func(topic *topics.Entity, post *posts.Entity) {
		if err := ReviewTopic(t.Context(), topic, post); err != nil {
			t.Fatal(err)
		}
	}} {
		for _, version := range []uint8{0, 1} {
			topic := topics.Entity{}
			post := posts.Entity{Content: content, SourceVersion: version}
			project(&topic, &post)
			want := "/file/img/hidden.webp"
			if version == 1 {
				want = "/file/img/visible.webp"
			}
			if topic.FirstImageURL != want {
				t.Fatalf("version %d first image = %q, want %q", version, topic.FirstImageURL, want)
			}
		}
	}
}
