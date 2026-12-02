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
	options.DialerRetries = 1
	options.DialTimeout = redisTimeout
	options.ReadTimeout = redisTimeout
	options.WriteTimeout = redisTimeout
	return options, nil
}

func connectRedis(rawURL, prefix string) (*redis.Client, error) {
	options, err := redisOptions(rawURL)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(options)
	ctx, cancel := redisContext(context.Background())
	defer cancel()
	if err := client.HPTTL(ctx, redisNamespace(prefix, "startup-check"), redisEntry).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("check Redis cache connection (Redis 7.4 or newer required): %w", err)
	}
	return client, nil
}

type redisBackend[V any] struct {
	loads     loadGroup[V]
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

func redisContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, redisTimeout)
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

// A concurrent fill with the same load token may already have won. Return
// that snapshot. An explicit write uses a different token and rejects this fill.
var redisFill = redis.NewScript(redisWriteField + `
if redis.call('HGET', KEYS[1], ARGV[2]) ~= ARGV[3] then
	local current = redis.call('HGET', KEYS[1], ARGV[1])
	if current and string.sub(current, 1, #ARGV[3]) == ARGV[3] then return current end
	return false
end
write(ARGV[1], ARGV[4], ARGV[5])
redis.call('HDEL', KEYS[1], ARGV[2])
return 'OK'
`)

var redisCompareAndSwap = redis.NewScript(redisWriteField + `
if (redis.call('HGET', KEYS[1], ARGV[1]) or '') ~= ARGV[3] then
	return 0
end
local action = ARGV[6]
if action == 'replace' then
	local expiry = redis.call('HPEXPIRETIME', KEYS[1], 'FIELDS', 1, ARGV[1])[1]
	if expiry <= 0 then return -1 end
	redis.call('HSET', KEYS[1], ARGV[1], ARGV[4])
	redis.call('HPEXPIREAT', KEYS[1], expiry, 'FIELDS', 1, ARGV[1])
elseif action ~= '' then
	write(ARGV[1], ARGV[4], ARGV[5])
end
redis.call('HDEL', KEYS[1], ARGV[2])
return 1
`)

// Internal cache values include fields hidden from the public JSON response.
// Use Go field names and preserve pointers to zero values such as *bool(false).
var redisCodec = &codec.MsgpackHandle{
	BasicHandle: codec.BasicHandle{TypeInfos: codec.NewTypeInfos([]string{"codec"})},
}

func encodeRedisValue[V any](value V) (string, error) {
	return encodeRedisSnapshot(uuid.NewString(), value)
}
func encodeRedisSnapshot[V any](token string, value V) (string, error) {
	var data []byte
	// A unique token prevents an old CAS from matching an identical re-created value.
	if err := codec.NewEncoderBytes(&data, redisCodec).Encode(value); err != nil {
		return "", fmt.Errorf("encode Redis cache value: %w", err)
	}
	return token + string(data), nil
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

func (b *redisBackend[V]) Get(ctx context.Context, key string) (V, bool, error) {
	ctx, cancel := redisContext(ctx)
	defer cancel()
	raw, err := b.client.HGet(ctx, b.namespace, redisEntry+key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return *new(V), false, err
	}
	return decodeRedisValue[V](raw)
}

func (b *redisBackend[V]) Take(ctx context.Context, key string) (V, bool, error) {
	ctx, cancel := redisContext(ctx)
	defer cancel()
	raw, err := redisTake.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key).Text()
	if err != nil && !errors.Is(err, redis.Nil) {
		return *new(V), false, err
	}
	return decodeRedisValue[V](raw)
}

func (b *redisBackend[V]) Set(ctx context.Context, key string, value V, ttl time.Duration) error {
	raw, err := encodeRedisValue(value)
	if err != nil {
		return err
	}
	return b.store(ctx, key, raw, ttl)
}

func (b *redisBackend[V]) store(ctx context.Context, key, raw string, ttl time.Duration) error {
	ctx, cancel := redisContext(ctx)
	defer cancel()
	return redisStore.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key, raw, redisTTL(ttl)).Err()
}

func (b *redisBackend[V]) Delete(ctx context.Context, key string) error {
	return b.store(ctx, key, "", 0)
}

func (b *redisBackend[V]) DeletePrefix(ctx context.Context, prefix string) error {
	if prefix == "" {
		return b.Clear(ctx)
	}
	ctx, cancel := redisContext(ctx)
	defer cancel()
	return redisDeletePrefix.Run(ctx, b.client, []string{b.namespace}, redisEntry+prefix, redisLoad+prefix).Err()
}

func (b *redisBackend[V]) Clear(ctx context.Context) error {
	ctx, cancel := redisContext(ctx)
	defer cancel()
	return b.client.Unlink(ctx, b.namespace).Err()
}

func (b *redisBackend[V]) Update(ctx context.Context, key string, update UpdateFunc[V]) error {
	ctx, cancel := redisContext(ctx)
	defer cancel()
	field := redisEntry + key
	for range 16 {
		old, err := b.client.HGet(ctx, b.namespace, field).Result()
		if err != nil && !errors.Is(err, redis.Nil) {
			return err
		}
		v, found, err := decodeRedisValue[V](old)
		if err != nil {
			return err
		}
		change, err := update(v, found)
		if err != nil {
			return err
		}
		if err = change.validate(found); err != nil {
			return err
		}
		var raw string
		kind, value, ttl := change.kind, change.value, change.ttl
		if kind == newDeadline || kind == preserveDeadline {
			raw, err = encodeRedisValue(value)
			if err != nil {
				return err
			}
		}
		ok, err := redisCompareAndSwap.Run(ctx, b.client, []string{b.namespace}, field, redisLoad+key, old, raw, redisTTL(ttl), string(kind)).Int()
		if ok == -1 {
			return ErrInvalidTTL
		}
		if err != nil || ok == 1 {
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

func (b *redisBackend[V]) beginLoad(ctx context.Context, key string) (V, bool, string, error) {
	ctx, cancel := redisContext(ctx)
	defer cancel()
	fields, err := redisBeginLoad.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key, uuid.NewString(), redisTTL(redisLoadTTL)).StringSlice()
	if err != nil {
		return *new(V), false, "", err
	}
	value, found, err := decodeRedisValue[V](fields[0])
	return value, found, fields[1], err
}

func (b *redisBackend[V]) fill(ctx context.Context, key string, value V, ttl time.Duration, token string) (V, error) {
	raw, err := encodeRedisSnapshot(token, value)
	if err != nil {
		return *new(V), err
	}
	ctx, cancel := redisContext(ctx)
	defer cancel()
	result, err := redisFill.Run(ctx, b.client, []string{b.namespace}, redisEntry+key, redisLoad+key, token, raw, redisTTL(ttl)).Text()
	if errors.Is(err, redis.Nil) {
		return *new(V), errLoadChanged
	}
	if err != nil {
		return *new(V), err
	}
	if result == "OK" {
		return value, nil
	}
	winner, _, err := decodeRedisValue[V](result)
	return winner, err
}

func (b *redisBackend[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	value, found, token, err := b.beginLoad(ctx, key)
	if err != nil || found {
		return value, err
	}
	return b.loads.Do(ctx, token, func() (V, error) {
		if value, found, err := b.Get(ctx, key); err != nil || found {
			return value, err
		}
		value, err := load(ctx)
		if err != nil {
			return *new(V), err
		}
		if err := ctx.Err(); err != nil {
			return *new(V), err
		}
		return b.fill(ctx, key, value, ttl, token)
	})
}
