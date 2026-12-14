package clientbroadcast

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/redis/go-redis/v9"
)

func (b *redisBackend) stream(scope Scope) string {
	return fmt.Sprintf("%s:v2:%s:%d", b.topic, scope.Kind, scope.ID)
}

func (b *redisBackend) Append(ctx context.Context, scope Scope, kind Kind) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	key := b.stream(scope)
	policy := policies[scope.Kind]
	if !scope.valid() || kind.String() == "" {
		return fmt.Errorf("invalid history append")
	}
	_, err := b.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		// Keep one extra anchor to validate a cursor at the retention boundary.
		p.XAdd(ctx, &redis.XAddArgs{Stream: key, MaxLen: int64(policy.size + 1), Values: []any{"kind", int(kind)}})
		if scope.Kind == CategoryKind {
			p.Set(ctx, b.topic+":report-version", newReportVersion(), 0)
		}
		if policy.ttl > 0 {
			p.Expire(ctx, key, policy.ttl)
		}
		return nil
	})
	return err
}

var streamID = regexp.MustCompile("^[0-9]{1,19}-[0-9]{1,19}$")

func (b *redisBackend) Read(ctx context.Context, scope Scope, after string) (Batch, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	key := b.stream(scope)
	if !scope.valid() {
		return Batch{}, fmt.Errorf("invalid history scope")
	}
	historySize := policies[scope.Kind].size
	if after == "0" || streamID.MatchString(after) {
		rows, err := b.client.XRangeN(ctx, key, after, "+", int64(historySize+1)).Result()
		if err != nil {
			return Batch{}, err
		}
		if len(rows) > 0 {
			batch := Batch{Cursor: rows[len(rows)-1].ID}
			if after != "0" {
				if rows[0].ID != after {
					batch.Reset = true
					return batch, nil
				}
				rows = rows[1:]
			}
			if len(rows) > historySize {
				batch.Reset = true
				return batch, nil
			}
			for _, row := range rows {
				kind, ok := row.Values["kind"].(string)
				if !ok {
					return Batch{}, fmt.Errorf("missing event kind: %s", row.ID)
				}
				code, err := strconv.ParseUint(kind, 10, 8)
				if err != nil || Kind(code).String() == "" {
					return Batch{}, fmt.Errorf("invalid event kind: %s", row.ID)
				}
				batch.Changes = append(batch.Changes, Change{row.ID, Kind(code)})
			}
			return batch, nil
		}
		if after == "0" {
			return emptyBatch(after), nil
		}
	}
	rows, err := b.client.XRevRangeN(ctx, key, "+", "-", 1).Result()
	if err != nil {
		return Batch{}, err
	}
	if len(rows) == 0 {
		return emptyBatch(after), nil
	}
	return Batch{Cursor: rows[0].ID, Reset: after != ""}, nil
}
