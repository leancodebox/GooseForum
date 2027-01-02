package topicunseenservice

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/internal/statetest"
)

func TestMain(m *testing.M) { os.Exit(statetest.Run(m)) }

var nextTestUserID atomic.Uint64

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
	userID := nextTestUserID.Add(1)
	start := time.Date(2026, 7, 17, 8, 0, 0, 0, time.UTC)
	activity := TopicActivity{TopicID: 42, LastPostID: 100, LastPostedAt: start.Add(-time.Hour)}

	first, err := Resolve(userID, []TopicActivity{activity}, start)
	if err != nil {
		t.Fatalf("first Resolve() error = %v", err)
	}
	if !first[42] {
		t.Fatal("first Resolve() unseen = false, want true")
	}

	refreshed, err := Resolve(userID, []TopicActivity{activity}, start.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("refreshed Resolve() error = %v", err)
	}
	if !refreshed[42] {
		t.Fatal("refreshed Resolve() cleared unseen during active visit")
	}

	if err := MarkVisited(userID, 42, 100, start.Add(6*time.Minute)); err != nil {
		t.Fatalf("MarkVisited() error = %v", err)
	}
	visited, err := Resolve(userID, []TopicActivity{activity}, start.Add(7*time.Minute))
	if err != nil {
		t.Fatalf("visited Resolve() error = %v", err)
	}
	if visited[42] {
		t.Fatal("visited Resolve() unseen = true, want false")
	}

	activity.LastPostID = 101
	activity.LastPostedAt = start.Add(8 * time.Minute)
	updated, err := Resolve(userID, []TopicActivity{activity}, start.Add(9*time.Minute))
	if err != nil {
		t.Fatalf("updated Resolve() error = %v", err)
	}
	if !updated[42] {
		t.Fatal("updated Resolve() unseen = false after a new post")
	}
}

func TestMarkVisitedDoesNotMoveBackward(t *testing.T) {
	userID := nextTestUserID.Add(1)
	now := time.Date(2026, 7, 17, 9, 0, 0, 0, time.UTC)
	if err := MarkVisited(userID, 42, 101, now); err != nil {
		t.Fatalf("latest MarkVisited() error = %v", err)
	}
	if err := MarkVisited(userID, 42, 100, now.Add(time.Minute)); err != nil {
		t.Fatalf("older MarkVisited() error = %v", err)
	}

	key := visitKey(userID, 42)
	values, err := trackingStore.ReadMany(t.Context(), []string{key})
	if err != nil {
		t.Fatalf("ReadState() error = %v", err)
	}
	lastSeenPostID, ok := decodeVisit(values[key])
	if !ok || lastSeenPostID != 101 {
		t.Fatalf("lastSeenPostID = %d, want 101", lastSeenPostID)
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

func TestHeartbeatCoalescesBurstsWithoutLosingVisitBoundary(t *testing.T) {
	id := nextTestUserID.Add(1)
	start := time.Now().UTC().Truncate(time.Second)
	for _, offset := range []time.Duration{0, time.Millisecond, -time.Second, time.Second, activeVisitWindow + 2*time.Second} {
		state, err := touchTracking(id, start.Add(offset))
		if err != nil {
			t.Fatal(err)
		}
		if offset < time.Second && !state.LastActiveAt.Equal(start) {
			t.Fatalf("unexpected burst heartbeat: %+v", state)
		}
		if offset > activeVisitWindow && !state.LastSeenAt.Equal(start.Add(time.Second)) {
			t.Fatalf("wrong previous visit: %+v", state)
		}
	}
}
