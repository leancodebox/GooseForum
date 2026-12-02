package sharedcache

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	stateImportBatchSize = 256
	stateImportMarker    = "badger-imported"
	stateImportSuffix    = ":import:"
)

// StateImportRule identifies a key range and combines values from independent
// Badger directories. A nil previous value means no record has been imported.
type StateImportRule struct {
	Prefix string
	Merge  func(previous, incoming []byte) ([]byte, error)
}

type StateImportResult struct {
	Eligible map[string]int
	Imported int
}

type stateImportRecord struct {
	key      string
	value    []byte
	deadline int64 // Unix milliseconds, or zero for a persistent field.
}

var beginStateImport = redis.NewScript(`
redis.call('HSET', KEYS[1], ARGV[1], 'pending')
redis.call('EXPIRE', KEYS[1], 3600)
return 1
`)

var writeStateImportBatch = redis.NewScript(`
if redis.call('HGET', KEYS[1], ARGV[1]) ~= 'pending' then
	return redis.error_reply('Badger state staging key was lost')
end
local time = redis.call('TIME')
local now = time[1] * 1000 + math.floor(time[2] / 1000)
for i = 2, #ARGV, 3 do
	local deadline = tonumber(ARGV[i + 2])
	if deadline == 0 or deadline > now then
		redis.call('HSET', KEYS[1], ARGV[i], ARGV[i + 1])
		if deadline > 0 then
			redis.call('HPEXPIREAT', KEYS[1], ARGV[i + 2], 'FIELDS', 1, ARGV[i])
		end
	end
end
redis.call('EXPIRE', KEYS[1], 3600)
return 1
`)

var publishStateImport = redis.NewScript(`
if redis.call('EXISTS', KEYS[2]) == 1 then
	return -1
end
if redis.call('HGET', KEYS[1], ARGV[1]) ~= 'pending' then
	return redis.error_reply('Badger state staging key was lost')
end
-- Redis does not roll back a successful RENAME if PERSIST fails afterwards.
if not redis.acl_check_cmd('PERSIST', KEYS[2]) then
	return redis.error_reply('Badger state import requires PERSIST permission on the Redis destination')
end
local count = redis.call('HLEN', KEYS[1]) - 1
redis.call('HSET', KEYS[1], ARGV[1], '1')
redis.call('RENAME', KEYS[1], KEYS[2])
redis.call('PERSIST', KEYS[2])
return count
`)

// CheckStateMigration guards upgrades with an existing local Badger database.
// Fresh Redis deployments can start without creating a Badger database.
func CheckStateMigration() error {
	backend := redisState()
	if backend == nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(badgerPath(), badger.ManifestFilename)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	ctx, cancel := redisContext()
	defer cancel()
	imported, err := backend.client.HExists(ctx, backend.namespace, stateImportMarker).Result()
	if err != nil {
		return err
	}
	if !imported {
		return errors.New("existing Badger state requires import-badger-state --apply before serving with Redis")
	}
	return nil
}

// ImportBadgerState validates a snapshot of each source. With apply enabled,
// it publishes all staged values at once into an unused Redis state namespace.
func ImportBadgerState(ctx context.Context, directories []string, rules []StateImportRule, apply bool) (StateImportResult, error) {
	result := StateImportResult{Eligible: make(map[string]int, len(rules))}
	paths, err := importSourcePaths(directories)
	if err != nil {
		return result, err
	}
	for _, rule := range rules {
		if rule.Prefix == "" || rule.Merge == nil {
			return result, errors.New("invalid Badger state import rule")
		}
		result.Eligible[rule.Prefix] = 0
	}
	destination := redisState()
	var stage *redisBackend[[]byte]
	if apply {
		if destination == nil {
			return result, errors.New("Badger state import requires cache.driver = redis")
		}
		checkCtx, cancel := context.WithTimeout(ctx, redisTimeout)
		exists, err := destination.client.Exists(checkCtx, destination.namespace).Result()
		cancel()
		if err != nil {
			return result, err
		}
		if exists != 0 {
			return result, errors.New("Redis state destination already exists")
		}
		stage = &redisBackend[[]byte]{
			client: destination.client, namespace: destination.namespace + stateImportSuffix + uuid.NewString(),
		}
		defer func() {
			ctx, cancel := redisContext()
			defer cancel()
			_ = stage.client.Unlink(ctx, stage.namespace).Err()
		}()
		startCtx, cancel := context.WithTimeout(ctx, redisTimeout)
		err = beginStateImport.Run(startCtx, stage.client, []string{stage.namespace}, stateImportMarker).Err()
		cancel()
		if err != nil {
			return result, err
		}
	}

	for i, path := range paths {
		err := scanBadgerState(ctx, path, rules, func(rule StateImportRule, records []stateImportRecord) error {
			result.Eligible[rule.Prefix] += len(records)
			if stage != nil {
				return stageStateImport(ctx, stage, rule, records, i > 0)
			}
			for _, record := range records {
				if _, err := rule.Merge(nil, record.value); err != nil {
					return fmt.Errorf("validate key %q: %w", record.key, err)
				}
			}
			return nil
		})
		if err != nil {
			return result, fmt.Errorf("read Badger state from %q: %w", path, err)
		}
	}
	if stage == nil {
		return result, nil
	}
	publishCtx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	n, err := publishStateImport.Run(publishCtx, destination.client, []string{stage.namespace, destination.namespace}, stateImportMarker).Int()
	if err != nil {
		return result, err
	}
	if n < 0 {
		return result, errors.New("Redis state destination changed during import")
	}
	result.Imported = n
	return result, nil
}

func importSourcePaths(directories []string) ([]string, error) {
	if len(directories) == 0 {
		directories = []string{badgerPath()}
	}
	paths := make([]string, 0, len(directories))
	seen := make(map[string]bool, len(directories))
	for _, directory := range directories {
		path, err := filepath.Abs(directory)
		if err != nil {
			return nil, err
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		if seen[path] {
			return nil, fmt.Errorf("Badger source %q was specified more than once", path)
		}
		seen[path] = true
		paths = append(paths, path)
	}
	return paths, nil
}

func scanBadgerState(ctx context.Context, path string, rules []StateImportRule, consume func(StateImportRule, []stateImportRecord) error) error {
	db, err := badger.Open(badger.DefaultOptions(path).WithReadOnly(true).WithLogger(nil))
	if err != nil {
		return err
	}
	err = db.View(func(txn *badger.Txn) error {
		for _, rule := range rules {
			if err := scanBadgerStateRange(ctx, txn, rule, consume); err != nil {
				return err
			}
		}
		return nil
	})
	return errors.Join(err, db.Close())
}

func scanBadgerStateRange(ctx context.Context, txn *badger.Txn, rule StateImportRule, consume func(StateImportRule, []stateImportRecord) error) error {
	opts := badger.DefaultIteratorOptions
	opts.Prefix = []byte(rule.Prefix)
	iter := txn.NewIterator(opts)
	defer iter.Close()
	records := make([]stateImportRecord, 0, stateImportBatchSize)
	for iter.Seek(opts.Prefix); iter.ValidForPrefix(opts.Prefix); iter.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		item := iter.Item()
		var record stateImportRecord
		record.key = string(item.Key())
		if item.ExpiresAt() > math.MaxInt64/1000 {
			return fmt.Errorf("invalid expiry for key %q", record.key)
		}
		record.deadline = int64(item.ExpiresAt()) * 1000
		value, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		record.value = value
		records = append(records, record)
		if len(records) == cap(records) {
			if err := consume(rule, records); err != nil {
				return err
			}
			records = records[:0]
		}
	}
	if len(records) != 0 {
		return consume(rule, records)
	}
	return nil
}

func stageStateImport(ctx context.Context, stage *redisBackend[[]byte], rule StateImportRule, records []stateImportRecord, mergeExisting bool) error {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	fields := make([]string, len(records))
	for i, record := range records {
		fields[i] = redisEntry + record.key
	}
	var values []any
	var deadlines []int64
	if mergeExisting {
		commands, err := stage.client.Pipelined(ctx, func(pipe redis.Pipeliner) error {
			pipe.HMGet(ctx, stage.namespace, fields...)
			pipe.HPExpireTime(ctx, stage.namespace, fields...)
			return nil
		})
		if err != nil {
			return err
		}
		values = commands[0].(*redis.SliceCmd).Val()
		deadlines = commands[1].(*redis.IntSliceCmd).Val()
	}

	args := make([]any, 1, 1+3*len(records))
	args[0] = stateImportMarker
	now := time.Now().UnixMilli()
	for i, record := range records {
		if record.deadline > 0 && record.deadline <= now {
			continue
		}
		var previous []byte
		if mergeExisting {
			if raw, ok := values[i].(string); ok && len(deadlines) > i && deadlines[i] != -2 {
				var err error
				previous, _, err = decodeRedisValue[[]byte](raw)
				if err != nil {
					return err
				}
				if deadlines[i] == -1 || record.deadline == 0 {
					record.deadline = 0
				} else {
					record.deadline = max(record.deadline, deadlines[i])
				}
			}
		}
		value, err := rule.Merge(previous, record.value)
		if err != nil {
			return fmt.Errorf("merge key %q: %w", record.key, err)
		}
		raw, err := encodeRedisValue(value)
		if err != nil {
			return err
		}
		args = append(args, fields[i], raw, record.deadline)
	}
	if len(args) == 1 {
		return nil
	}
	return writeStateImportBatch.Run(ctx, stage.client, []string{stage.namespace}, args...).Err()
}
