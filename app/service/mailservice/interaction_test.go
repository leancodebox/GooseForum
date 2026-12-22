package mailservice

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	nm "github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"testing"
	"time"
)

func TestReplacedDigestIsNotSent(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&nm.State{}); err != nil {
		t.Fatal(err)
	}
	s := nm.State{UserID: 99401, Enabled: true, Pending: 2}
	if err := nm.Save(s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&s) })
	sent, err := deliverDigest(1, &Digest{User: s.UserID})
	if sent || err != nil {
		t.Fatalf("stale digest: sent=%v err=%v", sent, err)
	}
	current, err := nm.Get(s.UserID)
	if err != nil || current.Pending != 2 {
		t.Fatalf("replacement task lost: pending=%d err=%v", current.Pending, err)
	}
}

func TestRestrictedMailAndGroupedSubject(t *testing.T) {
	item := interactionItem{TopicTitle: "Forum update", Count: 1, Label: "New reply"}
	post := posts.Entity{Content: "private text", UserId: 99}
	actor := interactionDetails(&item, false, "private title", time.Now(), &post)
	if actor != 0 || item.Preview != "" || item.TopicTitle != "Forum update" || item.CreatedAt != "" {
		t.Fatalf("private data leaked: %+v", item)
	}
	data := map[string]any{}
	if fillInteraction(data, "en", "", []interactionItem{item}) != "interaction" || data["Subject"] != "New reply · Forum update" {
		t.Fatal(data)
	}
	item.Count = 3
	if fillInteraction(data, "zh", "", []interactionItem{item}) != "interactionDigest" || data["Subject"] != "1 个讨论有 3 条新互动" {
		t.Fatal(data)
	}
}

func TestInteractionFrequency(t *testing.T) {
	p := pageConfig.DefaultInteraction()
	if !p.Valid() {
		t.Fatal("invalid defaults")
	}
	now := time.Now()
	s := nm.State{UserID: 12, Enabled: true, Visit: now.Add(-48 * time.Hour).UnixMilli(), Sent: now.Add(-24 * time.Hour).UnixMilli(), Count: 1}
	if !eligible(&s, p, now) {
		t.Fatal("first interval")
	}
	s.Count = 5
	if eligible(&s, p, now) {
		t.Fatal("unreturned cap")
	}
	s.Visit = now.Add(-time.Hour).UnixMilli()
	if !eligible(&s, p, now) || s.Count != 0 {
		t.Fatal("return")
	}
	s.Visit = now.Add(-90 * 24 * time.Hour).UnixMilli()
	if eligible(&s, p, now) {
		t.Fatal("inactive cap")
	}
	p.BackoffHours[1] = 2
	if p.Valid() {
		t.Fatal("decreasing backoff")
	}
}
