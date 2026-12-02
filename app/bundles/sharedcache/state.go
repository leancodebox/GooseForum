package sharedcache

import (
	"errors"
	"fmt"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

const stateNamespace = "persistent-state"

var (
	errInvalidStateKey = errors.New("sharedcache: invalid state key")
	errKeepState       = errors.New("sharedcache: keep state")
)

// StateAction selects how UpdateState handles a key.
type StateAction int

const (
	// StateKeep leaves the value and its expiration as they are.
	StateKeep StateAction = iota
	// StateSet stores the returned value with the supplied TTL. A non-positive
	// TTL makes the value persistent.
	StateSet
)

type stateUpdater = func(current []byte, exists bool) (StateAction, []byte, error)

func badgerPath() string {
	return preferences.GetString("badger.path", "./storage/badger")
}

func redisState() *redisBackend[[]byte] {
	client, namespace := selectedRedis(stateNamespace)
	if client == nil {
		return nil
	}
	return &redisBackend[[]byte]{client: client, namespace: namespace}
}

// ReadState returns the existing values for the given keys in one snapshot.
func ReadState(keys []string) (map[string][]byte, error) {
	if len(keys) == 0 {
		return map[string][]byte{}, nil
	}
	for _, key := range keys {
		if key == "" {
			return nil, errInvalidStateKey
		}
	}
	if backend := redisState(); backend != nil {
		return readRedisState(backend, keys)
	}
	return readBadgerState(keys)
}

// UpdateState atomically reads and updates one key. The updater may be retried
// after a conflict and must be free of side effects. A callback error leaves
// the value and its expiration as they are.
func UpdateState(key string, ttl time.Duration, update stateUpdater) error {
	if key == "" {
		return errInvalidStateKey
	}
	if backend := redisState(); backend != nil {
		err := backend.mutate(key, func(current []byte, exists bool) (string, time.Duration, error) {
			action, next, err := update(current, exists)
			if err != nil {
				return "", 0, err
			}
			switch action {
			case StateKeep:
				return "", 0, errKeepState
			case StateSet:
				// Badger returns a copy, including a non-nil empty slice.
				raw, err := encodeRedisValue(append([]byte{}, next...))
				return raw, ttl, err
			default:
				return "", 0, fmt.Errorf("sharedcache: unknown state action %d", action)
			}
		})
		if errors.Is(err, errKeepState) {
			return nil
		}
		return err
	}
	return updateBadgerState(key, ttl, update)
}

func readRedisState(backend *redisBackend[[]byte], keys []string) (map[string][]byte, error) {
	fields := make([]string, len(keys))
	for i, key := range keys {
		fields[i] = redisEntry + key
	}
	ctx, cancel := redisContext()
	defer cancel()
	values, err := backend.client.HMGet(ctx, backend.namespace, fields...).Result()
	if err != nil {
		return nil, err
	}
	result := make(map[string][]byte, len(keys))
	for i, value := range values {
		raw, _ := value.(string)
		decoded, found, err := decodeRedisValue[[]byte](raw)
		if err != nil {
			return nil, err
		}
		if found {
			result[keys[i]] = decoded
		}
	}
	return result, nil
}
