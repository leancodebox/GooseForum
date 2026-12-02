package sharedcache

import (
	"context"
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/internal/cachecore"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

const stateNamespace = "persistent-state"

var errInvalidStateKey = errors.New("sharedcache: invalid state key")

// State stores expiring business records in Badger (local) or Redis (shared).
type State interface {
	ReadMany(ctx context.Context, keys []string) (map[string][]byte, error)
	Update(ctx context.Context, key string, fn UpdateFunc[[]byte]) error
}

type stateStore struct{ backend func() (State, error) }

func NewState() State { return stateStore{backend: configuredState} }

func configuredState() (State, error) {
	if err := ConfigureFromPreferences(); err != nil {
		return nil, err
	}
	if selection.state != nil {
		return selection.state, nil
	}
	return openBadgerOnce()
}

type redisStateStore struct{ *redisBackend[[]byte] }

func badgerPath() string {
	return preferences.GetString("badger.path", "./storage/badger")
}

// ReadMany returns the existing values for the given keys in one snapshot.
func (s stateStore) ReadMany(ctx context.Context, keys []string) (map[string][]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return map[string][]byte{}, nil
	}
	for _, key := range keys {
		if key == "" {
			return nil, errInvalidStateKey
		}
	}
	backend, err := s.backend()
	if err != nil {
		return nil, err
	}
	return backend.ReadMany(ctx, keys)
}

func (s stateStore) Update(ctx context.Context, key string, update UpdateFunc[[]byte]) error {
	if key == "" {
		return errInvalidStateKey
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	b, err := s.backend()
	if err != nil {
		return err
	}
	return b.Update(ctx, key, func(current []byte, found bool) (Change[[]byte], error) {
		change, err := update(current, found)
		// Badger returns an empty slice for a present, zero-length value.
		kind, value, ttl := cachecore.Parts(change)
		if value == nil {
			switch kind {
			case cachecore.PreserveDeadline:
				change = Replace([]byte{})
			case cachecore.NewDeadline:
				change = SetTTL([]byte{}, ttl)
			}
		}
		return change, err
	})
}

func (backend redisStateStore) ReadMany(ctx context.Context, keys []string) (map[string][]byte, error) {
	fields := make([]string, len(keys))
	for i, key := range keys {
		fields[i] = redisEntry + key
	}
	ctx, cancel := redisContext(ctx)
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
