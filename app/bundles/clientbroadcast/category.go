package clientbroadcast

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func newReportVersion() string {
	id := uuid.New()
	return hex.EncodeToString(id[:])
}

func GlobalReportCursor(ctx context.Context) (string, error) {
	version, err := currentBackend().globalReportCursor(ctx)
	if version == "" && err == nil {
		return "global", nil
	}
	return version, err
}

func (store ringStore) globalReportCursor(ctx context.Context) (string, error) {
	pool := store[CategoryKind]
	pool.mu.Lock()
	defer pool.mu.Unlock()
	return pool.reportVersion, ctx.Err()
}

func (b *redisBackend) globalReportCursor(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	v, err := b.client.Get(ctx, b.topic+":report-version").Result()
	if err == redis.Nil {
		return "", nil
	}
	return v, err
}

// CategoryCursor represents the current authorized set, not a client-supplied
// subscription list. Report changes coalesce into one boolean on the wire.
func CategoryCursor(ctx context.Context, ids []uint64) (string, error) {
	if len(ids) == 0 {
		return "0", nil
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	h := sha256.New()
	bus := currentBackend()
	for group := range slices.Chunk(slices.Compact(ids), 128) {
		heads, err := bus.categoryHeads(ctx, group)
		if err != nil {
			return "", err
		}
		for i, id := range group {
			fmt.Fprintf(h, "%d:%s;", id, heads[i])
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:16]), nil
}

func (store ringStore) categoryHeads(ctx context.Context, ids []uint64) ([]string, error) {
	pool := store[CategoryKind]
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	heads := make([]string, len(ids))
	for i, id := range ids {
		if item := pool.channels.Get(Category(id)); item != nil {
			r := item.Value()
			heads[i] = r.id(r.seq)
		}
	}
	return heads, nil
}

func (b *redisBackend) categoryHeads(ctx context.Context, ids []uint64) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pipe := b.client.Pipeline()
	cmds := make([]*redis.XMessageSliceCmd, len(ids))
	for i, id := range ids {
		cmds[i] = pipe.XRevRangeN(ctx, b.stream(Category(id)), "+", "-", 1)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	heads := make([]string, len(ids))
	for i, cmd := range cmds {
		if rows := cmd.Val(); len(rows) > 0 {
			heads[i] = rows[0].ID
		}
	}
	return heads, nil
}
