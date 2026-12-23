package topicwrite

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/moderationLog"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topictimers"
	"gorm.io/gorm"
)

func TestSolvedTimerLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "timers.sqlite")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&moderationLog.Entity{}, &category.Entity{}, &posts.Entity{}, &solutions.Answer{}))
	must(db.Create(&category.Entity{Id: 3, CategoryType: category.Question, AutoCloseDays: 3}).Error)
	topic := topics.Entity{UserId: 1, Status: 1, MainCategoryId: 3}
	must(db.Create(&topic).Error)
	first := posts.Entity{TopicId: topic.Id, UserId: 1, PostNo: 2}
	second := posts.Entity{TopicId: topic.Id, UserId: 1, PostNo: 3}
	must(db.Create(&first).Error)
	must(db.Create(&second).Error)
	accept := func(postID uint64) {
		must(db.Transaction(func(tx *gorm.DB) error { return solutions.Accept(tx, topic.Id, 1, postID, 3) }))
	}
	revoke := func(postID uint64) {
		must(db.Transaction(func(tx *gorm.DB) error { return solutions.RemovePost(tx, topic.Id, postID) }))
	}
	getTimer := func() topictimers.Timer {
		var timer topictimers.Timer
		must(db.Where("topic_id = ?", topic.Id).Take(&timer).Error)
		return timer
	}
	accept(first.Id)
	old := getTimer()
	accept(second.Id)
	revoke(first.Id)
	if got := getTimer(); got.ID != old.ID || !got.ExecuteAt.Equal(old.ExecuteAt) {
		t.Fatal("additional answers changed the deadline")
	}
	revoke(second.Id)
	accept(first.Id)
	timer := getTimer()
	if timer.ID == old.ID {
		t.Fatal("new round reused stale timer")
	}
	process := func(timer topictimers.Timer, now time.Time) error { _, err := processTimer(db, timer, now); return err }
	must(process(old, old.ExecuteAt.Add(time.Hour)))
	// Simulate a reply approved after the stored topic counters were last updated.
	activity := timer.ExecuteAt.Add(-time.Hour)
	must(db.Table("posts").Where("id = ?", second.Id).UpdateColumn("created_at", activity).Error)
	must(process(timer, timer.ExecuteAt))
	next := getTimer()
	want := activity.Add(72 * time.Hour)
	if !next.ExecuteAt.Equal(want) {
		t.Fatalf("deadline = %v, want %v", next.ExecuteAt, want)
	}
	due, err := topictimers.DueWithDB(db, want.Add(-time.Minute), 100)
	must(err)
	if len(due) != 0 {
		t.Fatal("rescheduled timer selected early")
	}
	// A failed audit write must leave both the discussion and its plan intact.
	must(db.Exec("CREATE TRIGGER reject_close_log BEFORE INSERT ON moderation_logs BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END").Error)
	if err := process(timer, want); err == nil {
		t.Fatal("expected audit failure")
	}
	if getTimer().ID != timer.ID {
		t.Fatal("failed close consumed timer")
	}
	must(db.Exec("DROP TRIGGER reject_close_log").Error)

	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- process(timer, want) }()
	}
	close(start)
	for range 2 {
		err := <-results
		// A SQLite reader racing a committing writer may need the next cron tick.
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "locked") {
			t.Fatal(err)
		}
	}
	must(process(timer, want))
	var stored topics.Entity
	must(db.First(&stored, topic.Id).Error)
	if stored.DiscussionState != topics.DiscussionClosedByManager {
		t.Fatal("automatic close did not require moderator reopening")
	}
	var count int64
	must(db.Model(&moderationLog.Entity{}).Where("action = ?", "topicDiscussionAutoClosed").Count(&count).Error)
	if count != 1 {
		t.Fatalf("expected one automatic close, got %d", count)
	}
	var solved solutions.Solution
	must(db.Where("topic_id = ?", topic.Id).Take(&solved).Error)
	if solved.TopicTimerID != nil {
		t.Fatal("completed plan still linked")
	}
}
