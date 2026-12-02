package topicunseenservice

import (
	"os"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "topic-unseen-test-")
	if err != nil {
		panic(err)
	}
	preferences.Set("badger.path", dir)
	code := m.Run()
	sharedcache.CloseState()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestNextTrackingKeepsLastSeenDuringActiveVisit(t *testing.T) {
	start := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	current := trackingState{LastActiveAt: start, LastSeenAt: start.Add(-time.Hour)}

	next := nextTracking(current, start.Add(10*time.Minute))
	if !next.LastActiveAt.Equal(start.Add(10 * time.Minute)) {
		t.Fatalf("LastActiveAt = %v", next.LastActiveAt)
	}
	if !next.LastSeenAt.Equal(current.LastSeenAt) {
		t.Fatalf("LastSeenAt = %v, want %v", next.LastSeenAt, current.LastSeenAt)
	}
}

func TestBadgerTrackingFlow(t *testing.T) {
	start := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	activity := TopicActivity{TopicID: 42, LastPostID: 100, LastPostedAt: start.Add(-time.Hour)}

	first, err := Resolve(7, []TopicActivity{activity}, start)
	if err != nil {
		t.Fatalf("first Resolve() error = %v", err)
	}
	if !first[42] {
		t.Fatal("first Resolve() unseen = false, want true")
	}

	refreshed, err := Resolve(7, []TopicActivity{activity}, start.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("refreshed Resolve() error = %v", err)
	}
	if !refreshed[42] {
		t.Fatal("refreshed Resolve() cleared unseen during active visit")
	}

	if err := MarkVisited(7, 42, 100, start.Add(6*time.Minute)); err != nil {
		t.Fatalf("MarkVisited() error = %v", err)
	}
	visited, err := Resolve(7, []TopicActivity{activity}, start.Add(7*time.Minute))
	if err != nil {
		t.Fatalf("visited Resolve() error = %v", err)
	}
	if visited[42] {
		t.Fatal("visited Resolve() unseen = true, want false")
	}

	activity.LastPostID = 101
	activity.LastPostedAt = start.Add(8 * time.Minute)
	updated, err := Resolve(7, []TopicActivity{activity}, start.Add(9*time.Minute))
	if err != nil {
		t.Fatalf("updated Resolve() error = %v", err)
	}
	if !updated[42] {
		t.Fatal("updated Resolve() unseen = false after a new post")
	}
}

func TestMarkVisitedDoesNotMoveBackward(t *testing.T) {
	now := time.Date(2026, 7, 17, 9, 0, 0, 0, time.UTC)
	if err := MarkVisited(7, 42, 101, now); err != nil {
		t.Fatalf("latest MarkVisited() error = %v", err)
	}
	if err := MarkVisited(7, 42, 100, now.Add(time.Minute)); err != nil {
		t.Fatalf("older MarkVisited() error = %v", err)
	}

	key := visitKey(7, 42)
	values, err := sharedcache.ReadState([]string{key})
	if err != nil {
		t.Fatalf("ReadState() error = %v", err)
	}
	lastSeenPostID, ok := decodeVisit(values[key])
	if !ok || lastSeenPostID != 101 {
		t.Fatalf("lastSeenPostID = %d, want 101", lastSeenPostID)
	}
}

func TestMergeTopicStateRetainsLatestProgress(t *testing.T) {
	now := time.Now().Truncate(time.Millisecond)
	first := trackingState{LastActiveAt: now, LastSeenAt: now.Add(-time.Hour)}
	second := trackingState{LastActiveAt: now.Add(-time.Minute), LastSeenAt: now.Add(-10 * time.Minute)}
	merged, err := MergeTrackingState(encodeTracking(first), encodeTracking(second))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decodeTracking(merged)
	if !ok || !got.LastActiveAt.Equal(first.LastActiveAt) || !got.LastSeenAt.Equal(second.LastSeenAt) {
		t.Fatalf("merged tracking = %+v", got)
	}
	merged, err = MergeVisitState(encodeVisit(101), encodeVisit(100))
	if err != nil {
		t.Fatal(err)
	}
	if post, ok := decodeVisit(merged); !ok || post != 101 {
		t.Fatalf("merged visit = %d, valid = %v", post, ok)
	}
}

func TestNextTrackingMovesLastSeenAfterInactiveGap(t *testing.T) {
	start := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	current := trackingState{LastActiveAt: start, LastSeenAt: start.Add(-time.Hour)}

	next := nextTracking(current, start.Add(31*time.Minute))
	if !next.LastSeenAt.Equal(start) {
		t.Fatalf("LastSeenAt = %v, want %v", next.LastSeenAt, start)
	}
}

func TestMinLastSeenAtUsesTwoDayFloor(t *testing.T) {
	now := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	if got := minLastSeenAt(time.Time{}, now); !got.Equal(now.Add(-trackingTTL)) {
		t.Fatalf("minLastSeenAt(zero) = %v", got)
	}
	recent := now.Add(-time.Hour)
	if got := minLastSeenAt(recent, now); !got.Equal(recent) {
		t.Fatalf("minLastSeenAt(recent) = %v", got)
	}
}

func TestResolveUnseenUsesLastPostedAndLastVisited(t *testing.T) {
	now := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	baseline := now.Add(-12 * time.Hour)
	activities := []TopicActivity{
		{TopicID: 1, LastPostID: 11, LastPostedAt: now.Add(-time.Hour)},
		{TopicID: 2, LastPostID: 22, LastPostedAt: now.Add(-time.Hour)},
		{TopicID: 3, LastPostID: 33, LastPostedAt: now.Add(-24 * time.Hour)},
	}
	visited := map[uint64]uint64{
		2: 22,
	}

	got := resolveUnseen(activities, visited, baseline)
	if !got[1] {
		t.Fatal("topic 1 unseen = false, want true")
	}
	if got[2] {
		t.Fatal("topic 2 unseen = true after newer visit")
	}
	if got[3] {
		t.Fatal("topic 3 unseen = true before baseline")
	}
}
