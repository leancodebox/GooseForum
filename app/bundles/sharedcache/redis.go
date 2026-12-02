package sharedcache

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/ugorji/go/codec"
)

const (
	defaultRedisURL = "redis://127.0.0.1:6379/0"
	redisTimeout    = 2 * time.Second
	redisLoadTTL    = time.Minute
	redisEntry      = "entry:"
	redisLoad       = "load:"
)

func redisOptions(rawURL string) (*redis.Options, error) {
	options, err := redis.ParseURL(strings.TrimSpace(rawURL))
	if err != nil {
		// Parse errors can contain the URL, including credentials.
		return nil, errors.New("invalid cache.redis.url")
	}
	options.ContextTimeoutEnabled = true
	// A lost response to a successful Take or update must not replay the write.
	options.MaxRetries = -1
	return options, nil
}

func connectRedis(rawURL, prefix string) (*redis.Client, error) {
	options, err := redisOptions(rawURL)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(options)
	ctx, cancel := redisContext()
	defer cancel()
	if err := client.HPTTL(ctx, redisNamespace(prefix, "startup-check"), redisEntry).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("check Redis cache connection (Redis 7.4 or newer required): %w", err)
	}
	return client, nil
}

type redisBackend[V any] struct {
	client    *redis.Client
	namespace string
}

func newRedisBackend[V any](client *redis.Client, prefix, name string) *redisBackend[V] {
	return &redisBackend[V]{client: client, namespace: redisNamespace(prefix, name)}
}

func redisNamespace(prefix, name string) string {
	// Length-delimit the deployment prefix and version the wire format.
	return "gooseforum:cache:v1:" + strconv.Itoa(len(prefix)) + ":" + prefix + ":" + name
}

func redisContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), redisTimeout)
}

// Each namespace is a hash with Redis-managed per-field TTLs. Mutations of
// existing values compare their unique write tokens, including across expiry.
const redisWriteField = `
local function write(field, value, ttl)
	if value == '' then
		redis.call('HDEL', KEYS[1], field)
		return
	end
	redis.call('HSET', KEYS[1], field, value)
	if tonumber(ttl) > 0 then
		redis.call('HPEXPIRE', KEYS[1], ttl, 'FIELDS', 1, field)
	end
end
`

var redisStore = redis.NewScript(redisWriteField + `
write(ARGV[1], ARGV[3], ARGV[4])
redis.call('HDEL', KEYS[1], ARGV[2])
return 1
`)

var redisTake = redis.NewScript(`
local value = redis.call('HGET', KEYS[1], ARGV[1])
redis.call('HDEL', KEYS[1], ARGV[1], ARGV[2])
return value
`)

var redisDeletePrefix = redis.NewScript(`
local entryPrefix, loadPrefix = ARGV[1], ARGV[2]
for _, field in ipairs(redis.call('HKEYS', KEYS[1])) do
	if string.sub(field, 1, #entryPrefix) == entryPrefix or string.sub(field, 1, #loadPrefix) == loadPrefix then
		redis.call('HDEL', KEYS[1], field)
	end
end
return 1
`)

var redisBeginLoad = redis.NewScript(redisWriteField + `
local value = redis.call('HGET', KEYS[1], ARGV[1])
if value then
	return {value, ''}
end
local token = redis.call('HGET', KEYS[1], ARGV[2])
if not token then
	token = ARGV[3]
	write(ARGV[2], token, ARGV[4])
end
return {'', token}
`)

var redisFill = redis.NewScript(redisWriteField + `
if redis.call('HGET', KEYS[1], ARGV[2]) ~= ARGV[3] then
	return 0
end
write(ARGV[1], ARGV[4], ARGV[5])
redis.call('HDEL', KEYS[1], ARGV[2])
return 1
`)

var redisCompareAndSwap = redis.NewScript(redisWriteField + `
if (redis.call('HGET', KEYS[1], ARGV[1]) or '') ~= ARGV[3] then
	return 0
end
write(ARGV[1], ARGV[4], ARGV[5])
redis.call('HDEL', KEYS[1], ARGV[2])
return 1
`)

// Internal cache values include fields hidden from the public JSON response.
// Use Go field names and preserve pointers to zero values such as *bool(false).
var redisCodec = &codec.MsgpackHandle{
	BasicHandle: codec.BasicHandle{TypeInfos: codec.NewTypeInfos([]string{"codec"})},
}

func encodeRedisValue[V any](value V) (string, error) {
	var data []byte
	// A unique token prevents an old CAS from matching an identical re-created value.
	if err := codec.NewEncoderBytes(&data, redisCodec).Encode(value); err != nil {
		return "", fmt.Errorf("encode Redis cache value: %w", err)
	}
	return uuid.NewString() + string(data), nil
}

func decodeRedisValue[V any](raw string) (V, bool, error) {
	var value V
	if raw == "" {
		return value, false, nil
	}
	if len(raw) <= 36 {
		return value, false, errors.New("invalid Redis cache value")
	}
	if err := codec.NewDecoderBytes([]byte(raw[36:]), redisCodec).Decode(&value); err != nil {
		return value, false, fmt.Errorf("decode Redis cache value: %w", err)
	}
	return value, true, nil
}

func redisTTL(ttl time.Duration) int64 {
	if ttl <= 0 {
		return 0
	}
	return max(1, ttl.Milliseconds())
}

func (b *redisBackend[V]) Get(key string) (V, bool, error) {
	ctx, cancel := redisContext()
	defer cancel()
	raw, err := b.client.HGet(ctx, b.namespace, redisEntry+key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return *new(V), false, err
	}
	return decodeRedisValue[V](raw)
}

func (b *redisBackend[V]) Take(key string) (V, bool, error) {
	ctx, cancel := redisContext()
	defer cancel()
	raw, err := redisTake.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key).Text()
	if err != nil && !errors.Is(err, redis.Nil) {
		return *new(V), false, err
	}
	return decodeRedisValue[V](raw)
}

func (b *redisBackend[V]) Set(key string, value V, ttl time.Duration) error {
	raw, err := encodeRedisValue(value)
	if err != nil {
		return err
	}
	return b.store(key, raw, ttl)
}

func (b *redisBackend[V]) store(key, raw string, ttl time.Duration) error {
	ctx, cancel := redisContext()
	defer cancel()
	return redisStore.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key, raw, redisTTL(ttl)).Err()
}

func (b *redisBackend[V]) Delete(key string) error {
	return b.store(key, "", 0)
}

func (b *redisBackend[V]) DeletePrefix(prefix string) error {
	if prefix == "" {
		return b.Clear()
	}
	ctx, cancel := redisContext()
	defer cancel()
	return redisDeletePrefix.Run(ctx, b.client, []string{b.namespace}, redisEntry+prefix, redisLoad+prefix).Err()
}

func (b *redisBackend[V]) Clear() error {
	ctx, cancel := redisContext()
	defer cancel()
	return b.client.Unlink(ctx, b.namespace).Err()
}

func (b *redisBackend[V]) UpdateIfPresent(key string, update func(V) V, ttl time.Duration) (bool, error) {
	return b.atomicUpdate(key, func(value V, _ bool) (V, time.Duration, error) {
		return update(value), ttl, nil
	}, true)
}

func (b *redisBackend[V]) atomicUpdate(key string, update func(V, bool) (V, time.Duration, error), onlyIfPresent bool) (bool, error) {
	updated := false
	err := b.mutate(key, func(value V, found bool) (string, time.Duration, error) {
		updated = !onlyIfPresent || found
		if !updated {
			// Also invalidate a pending fill when the value is missing.
			return "", 0, nil
		}
		value, ttl, err := update(value, found)
		if err != nil {
			return "", 0, err
		}
		// UpdateIfPresent accepts a non-expiring value. AtomicUpdate uses
		// a non-positive TTL to delete the entry.
		if ttl <= 0 && !onlyIfPresent {
			return "", 0, nil
		}
		raw, err := encodeRedisValue(value)
		return raw, ttl, err
	})
	return updated && err == nil, err
}

func (b *redisBackend[V]) mutate(key string, update func(V, bool) (string, time.Duration, error)) error {
	ctx, cancel := redisContext()
	defer cancel()
	keys := []string{b.namespace}
	field := redisEntry + key
	for range 16 {
		old, err := b.client.HGet(ctx, b.namespace, field).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			return err
		}
		value, found, err := decodeRedisValue[V](old)
		if err != nil {
			return err
		}
		next, ttl, err := update(value, found)
		if err != nil {
			return err
		}
		changed, err := redisCompareAndSwap.Run(ctx, b.client, keys, field, redisLoad+key, old, next, redisTTL(ttl)).Int()
		if err != nil || changed == 1 {
			return err
		}
		select {
		case <-time.After(time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return errors.New("Redis cache entry changed during update")
}

func (b *redisBackend[V]) beginLoad(key string) (V, bool, string, error) {
	ctx, cancel := redisContext()
	defer cancel()
	fields, err := redisBeginLoad.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key, uuid.NewString(), redisTTL(redisLoadTTL)).StringSlice()
	if err != nil {
		return *new(V), false, "", err
	}
	value, found, err := decodeRedisValue[V](fields[0])
	return value, found, fields[1], err
}

func (b *redisBackend[V]) getOrLoad(c *Cache[V], key string, load func() (V, error), ttl time.Duration) (V, error) {
	value, found, err := b.Get(key)
	var token string
	if err == nil && !found {
		value, found, token, err = b.beginLoad(key)
	}
	if err != nil {
		c.logError("redis read", err)
		value, err = load()
		if err != nil {
			return *new(V), err
		}
		return value, nil
	}
	if found {
		return value, nil
	}
	// Invalidation removes this key's token. Later callers start a new flight.
	result, err, _ := c.group.Do(token, func() (any, error) {
		value, found, err := b.Get(key)
		if err != nil {
			c.logError("redis read", err)
		}
		if found {
			return loadResult[V]{value}, nil
		}
		value, err = load()
		if err != nil {
			return nil, err
		}
		c.logError("redis fill", b.fill(key, value, ttl, token))
		return loadResult[V]{value}, nil
	})
	if err != nil {
		return *new(V), err
	}
	return result.(loadResult[V]).value, nil
}

func (b *redisBackend[V]) fill(key string, value V, ttl time.Duration, token string) error {
	raw, err := encodeRedisValue(value)
	if err != nil {
		return err
	}
	ctx, cancel := redisContext()
	defer cancel()
	return redisFill.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key, token, raw, redisTTL(ttl)).Err()
}
