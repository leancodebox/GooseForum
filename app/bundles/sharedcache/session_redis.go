package sharedcache

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type redisSessionBackend[T any] struct {
	client    *redis.Client
	namespace string
	adapter   sessionAdapter[T]
}

// The epoch fences lookups across Redis key loss. Per-user generations fence
// revocations without invalidating other users' sessions or in-flight lookups.
const redisAuthEpoch = `
local function epoch(candidate)
	local current = redis.call('HGET', KEYS[1], 'epoch')
	if not current then
		redis.call('HSET', KEYS[1], 'epoch', candidate)
		return candidate
	end
	return current
end
`

const redisAuthTime = `
local time = redis.call('TIME')
local now = time[1] * 1000 + math.floor(time[2] / 1000)
`

var readAuthGeneration = redis.NewScript(redisAuthEpoch + redisAuthTime + `
return {epoch(ARGV[1]), redis.call('HGET', KEYS[1], 'generation') or '0', tostring(now + tonumber(ARGV[2]))}
`)

var invalidateAuthUser = redis.NewScript(redisAuthEpoch + `
epoch(ARGV[1])
redis.call('HINCRBY', KEYS[1], 'generation', 1)
local generation = redis.call('HGET', KEYS[1], 'generation')
redis.call('HSET', KEYS[1], ARGV[2], generation)
redis.call('HPEXPIRE', KEYS[1], ARGV[3], 'FIELDS', 1, ARGV[2])
return 1
`)

var storeAuthToken = redis.NewScript(redisAuthTime + `
-- A lookup that predates a revocation must expire before its user marker,
-- even if the client sent this command long before Redis executed it.
local deadline = math.min(tonumber(ARGV[8]), now + tonumber(ARGV[7]))
if deadline <= now then
	return 0
end
if redis.call('HGET', KEYS[1], 'epoch') ~= ARGV[1] then
	return 0
end
local user = ARGV[3]
local generation = redis.call('HGET', KEYS[1], user)
if generation then
	-- Redis integers are decimal strings; Lua numbers cannot represent every integer.
	if #generation > #ARGV[2] or (#generation == #ARGV[2] and generation > ARGV[2]) then
		return 0
	end
else
	generation = '0'
	redis.call('HSET', KEYS[1], user, generation)
end
redis.call('HPEXPIRE', KEYS[1], ARGV[6], 'FIELDS', 1, user)
redis.call('HSET', KEYS[1], ARGV[4], user .. '\n' .. generation .. '\n' .. ARGV[5])
redis.call('HPEXPIREAT', KEYS[1], deadline, 'FIELDS', 1, ARGV[4])
return 1
`)

const readCurrentAuthToken = `
local function read(field)
	local value = redis.call('HGET', KEYS[1], field)
	if not value then
		return false
	end
	local user, generation = string.match(value, '^([^\n]+)\n(%d+)\n')
	if user and redis.call('HGET', KEYS[1], user) == generation then
		return value
	end
	return false
end
`

var getAuthToken = redis.NewScript(readCurrentAuthToken + `
return read(ARGV[1])
`)

var updateAuthToken = redis.NewScript(readCurrentAuthToken + `
local field = ARGV[1]
if read(field) ~= ARGV[2] then
	return 0
end
local deadline = redis.call('HPEXPIRETIME', KEYS[1], 'FIELDS', 1, field)[1]
if deadline <= 0 then
	return 0
end
redis.call('HSET', KEYS[1], field, ARGV[3])
redis.call('HPEXPIREAT', KEYS[1], deadline, 'FIELDS', 1, field)
return 1
`)

func (c *redisSessionBackend[T]) run(script *redis.Script, args ...any) *redis.Cmd {
	ctx, cancel := redisContext()
	defer cancel()
	return script.Run(ctx, c.client, []string{c.namespace}, args...)
}

func (c *redisSessionBackend[T]) generation() sessionGeneration {
	result, err := c.run(readAuthGeneration, uuid.NewString(), sessionCacheTTL.Milliseconds()).StringSlice()
	if err != nil {
		logRedisAuthError("generation", err)
		return sessionGeneration{}
	}
	version, err := strconv.ParseUint(result[1], 10, 64)
	if err != nil {
		logRedisAuthError("decode generation", err)
		return sessionGeneration{}
	}
	deadline, err := strconv.ParseInt(result[2], 10, 64)
	if err != nil {
		logRedisAuthError("decode lookup deadline", err)
		return sessionGeneration{}
	}
	return sessionGeneration{epoch: result[0], version: version, redisDeadline: deadline}
}

func (c *redisSessionBackend[T]) store(key string, session T, now time.Time, generation sessionGeneration) bool {
	if generation.epoch == "" {
		return true
	}
	ttl := time.Until(now.Add(sessionCacheTTL))
	if ttl <= 0 {
		return false
	}
	data, err := json.Marshal(session)
	if err != nil {
		logRedisAuthError("encode session", err)
		return true
	}
	stored, err := c.run(storeAuthToken, generation.epoch, generation.version, authUserField(c.adapter.metadata(session).UserID),
		"token:"+key, data, sessionCacheTTL.Milliseconds(), max(1, ttl.Milliseconds()), generation.redisDeadline).Int()
	if err != nil {
		logRedisAuthError("store", err)
		return true
	}
	return stored == 1
}

func (c *redisSessionBackend[T]) getSession(key string, now time.Time) (T, bool) {
	_, _, session, found := c.get("token:" + key)
	if !found || !c.adapter.metadata(session).ExpiresAt.After(now) {
		var zero T
		return zero, false
	}
	return session, true
}

func (c *redisSessionBackend[T]) get(field string) (raw, header string, session T, found bool) {
	raw, err := c.run(getAuthToken, field).Text()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			logRedisAuthError("get", err)
		}
		return "", "", session, false
	}
	_, value, _ := strings.Cut(raw, "\n")
	_, payload, _ := strings.Cut(value, "\n")
	if err := json.Unmarshal([]byte(payload), &session); err != nil {
		logRedisAuthError("decode session", err)
		return "", "", session, false
	}
	return raw, raw[:len(raw)-len(payload)], session, true
}

func (c *redisSessionBackend[T]) UpdateTimes(key string, id uint64, expiresAt, lastSeenAt time.Time) {
	field := "token:" + key
	for range 3 {
		raw, header, current, found := c.get(field)
		if !found {
			return
		}
		session, changed := c.adapter.updateTimes(current, id, expiresAt, lastSeenAt)
		if !changed {
			return
		}
		data, err := json.Marshal(session)
		if err != nil {
			logRedisAuthError("encode session", err)
			return
		}
		updated, err := c.run(updateAuthToken, field, raw, header+string(data)).Int()
		if err != nil {
			logRedisAuthError("update", err)
			return
		}
		if updated == 1 {
			return
		}
	}
}

func (c *redisSessionBackend[T]) InvalidateUser(userID uint64) {
	if err := c.run(invalidateAuthUser, uuid.NewString(), authUserField(userID), sessionCacheTTL.Milliseconds()).Err(); err != nil {
		logRedisAuthError("invalidate user", err)
	}
}

func authUserField(userID uint64) string {
	return "user:" + strconv.FormatUint(userID, 10)
}

func logRedisAuthError(operation string, err error) {
	slog.Error("Redis session cache operation failed", "operation", operation, "error", err)
}
