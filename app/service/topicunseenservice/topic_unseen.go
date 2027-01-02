package topicunseenservice

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
)

var trackingStore = sharedcache.NewState()

const (
	trackingTTL         = 48 * time.Hour
	activeVisitWindow   = 30 * time.Minute
	valueVersion        = byte(1)
	trackingValueSize   = 17
	visitValueSize      = 9
	keyPrefix           = "topic-unseen:v2:"
	trackingStatePrefix = keyPrefix + "user:"
	visitStatePrefix    = keyPrefix + "visit:"
)

type TopicActivity struct {
	TopicID      uint64
	LastPostID   uint64
	LastPostedAt time.Time
}

type trackingState struct {
	LastActiveAt time.Time
	LastSeenAt   time.Time
}

// TouchUser advances the user's activity heartbeat without resolving topics.
func TouchUser(userID uint64, now time.Time) error {
	if userID == 0 {
		return nil
	}
	_, err := touchTracking(userID, now)
	return err
}

// Resolve returns per-topic unseen state and advances the user's activity heartbeat.
func Resolve(userID uint64, activities []TopicActivity, now time.Time) (map[uint64]bool, error) {
	result := make(map[uint64]bool, len(activities))
	if userID == 0 || len(activities) == 0 {
		return result, nil
	}
	tracking, err := touchTracking(userID, now)
	if err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(activities))
	for _, activity := range activities {
		if activity.TopicID > 0 {
			keys = append(keys, visitKey(userID, activity.TopicID))
		}
	}
	values, err := trackingStore.ReadMany(context.Background(), keys)
	if err != nil {
		return nil, err
	}
	visited := make(map[uint64]uint64, len(values))
	for _, activity := range activities {
		value, exists := values[visitKey(userID, activity.TopicID)]
		if !exists {
			continue
		}
		lastSeenPostID, ok := decodeVisit(value)
		if ok {
			visited[activity.TopicID] = lastSeenPostID
		}
	}
	return resolveUnseen(activities, visited, minLastSeenAt(tracking.LastSeenAt, now)), nil
}

// MarkVisited records a successful topic detail visit and refreshes user activity.
func MarkVisited(userID, topicID, lastSeenPostID uint64, now time.Time) error {
	if userID == 0 || topicID == 0 || lastSeenPostID == 0 {
		return nil
	}
	_, trackingErr := touchTracking(userID, now)
	visitErr := trackingStore.Update(context.Background(), visitKey(userID, topicID), func(current []byte, exists bool) (sharedcache.Change[[]byte], error) {
		if exists {
			currentPostID, ok := decodeVisit(current)
			if ok && lastSeenPostID <= currentPostID {
				return sharedcache.SetTTL(current, trackingTTL), nil
			}
		}
		return sharedcache.SetTTL(encodeVisit(lastSeenPostID), trackingTTL), nil
	})
	return errors.Join(trackingErr, visitErr)
}

func touchTracking(userID uint64, now time.Time) (trackingState, error) {
	var result trackingState
	err := trackingStore.Update(context.Background(), userKey(userID), func(current []byte, exists bool) (sharedcache.Change[[]byte], error) {
		state := trackingState{}
		if exists {
			state, _ = decodeTracking(current)
		}
		// One heartbeat per second is sufficient for a 30-minute visit.
		// Parallel page loads must not contend on the same CAS or move time back.
		if !state.LastActiveAt.IsZero() && now.Sub(state.LastActiveAt) < time.Second {
			result = state
			return sharedcache.Keep[[]byte](), nil
		}
		result = nextTracking(state, now)
		return sharedcache.SetTTL(encodeTracking(result), trackingTTL), nil
	})
	return result, err
}

func nextTracking(current trackingState, now time.Time) trackingState {
	if now.IsZero() {
		return current
	}
	if current.LastActiveAt.IsZero() {
		return trackingState{LastActiveAt: now, LastSeenAt: current.LastSeenAt}
	}
	if !now.After(current.LastActiveAt) {
		return current
	}
	next := current
	if now.Sub(current.LastActiveAt) > activeVisitWindow {
		next.LastSeenAt = current.LastActiveAt
	}
	next.LastActiveAt = now
	return next
}

func minLastSeenAt(lastSeenAt, now time.Time) time.Time {
	floor := now.Add(-trackingTTL)
	if lastSeenAt.After(floor) {
		return lastSeenAt
	}
	return floor
}

func resolveUnseen(activities []TopicActivity, visited map[uint64]uint64, baseline time.Time) map[uint64]bool {
	result := make(map[uint64]bool, len(activities))
	for _, activity := range activities {
		if activity.TopicID == 0 || activity.LastPostID == 0 || activity.LastPostedAt.IsZero() || !activity.LastPostedAt.After(baseline) {
			continue
		}
		lastSeenPostID, exists := visited[activity.TopicID]
		result[activity.TopicID] = !exists || activity.LastPostID > lastSeenPostID
	}
	return result
}

func userKey(userID uint64) string {
	return trackingStatePrefix + strconv.FormatUint(userID, 10)
}

func visitKey(userID, topicID uint64) string {
	return fmt.Sprintf("%s%d:%d", visitStatePrefix, userID, topicID)
}

func encodeTracking(state trackingState) []byte {
	value := make([]byte, trackingValueSize)
	value[0] = valueVersion
	binary.BigEndian.PutUint64(value[1:9], encodeTime(state.LastActiveAt))
	binary.BigEndian.PutUint64(value[9:17], encodeTime(state.LastSeenAt))
	return value
}

func decodeTracking(value []byte) (trackingState, bool) {
	if len(value) != trackingValueSize || value[0] != valueVersion {
		return trackingState{}, false
	}
	return trackingState{
		LastActiveAt: decodeTime(binary.BigEndian.Uint64(value[1:9])),
		LastSeenAt:   decodeTime(binary.BigEndian.Uint64(value[9:17])),
	}, true
}

func encodeVisit(lastSeenPostID uint64) []byte {
	value := make([]byte, visitValueSize)
	value[0] = valueVersion
	binary.BigEndian.PutUint64(value[1:9], lastSeenPostID)
	return value
}

func decodeVisit(value []byte) (uint64, bool) {
	if len(value) != visitValueSize || value[0] != valueVersion {
		return 0, false
	}
	return binary.BigEndian.Uint64(value[1:9]), true
}

func encodeTime(value time.Time) uint64 {
	if value.IsZero() {
		return 0
	}
	return uint64(value.UnixMilli())
}

func decodeTime(value uint64) time.Time {
	if value == 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(value)).UTC()
}
