package usersearchservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/meiliconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/meilisearch/meilisearch-go"
)

const Index = "users"

type Hit struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
}

type restriction struct {
	Kind  string `json:"kind"`
	Until int64  `json:"until"`
}

type document struct {
	Hit
	Status restriction `json:"status"`
}

func makeDocument(row users.SearchRow) document {
	kind := row.RestrictionStatus
	if kind == "" {
		kind = users.RestrictionNormal
	}
	status := restriction{Kind: kind}
	if row.RestrictionUntil != nil {
		status.Until = row.RestrictionUntil.UnixMilli()
	}
	return document{Hit{strconv.FormatUint(row.Id, 10), row.Username, row.Nickname}, status}
}

var delays = [...]time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute}

type cooldown struct {
	mu         sync.Mutex
	failures   int
	retryAt    time.Time
	probe      bool
	generation uint64
}

func (g *cooldown) begin(now time.Time) (uint64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.probe || now.Before(g.retryAt) {
		return 0, false
	}
	g.probe = g.failures > 0
	return g.generation, true
}

func (g *cooldown) finish(gen uint64, err error, canceled bool, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.generation != gen {
		return
	}
	g.probe = false
	if canceled {
		return
	}
	if err == nil {
		if g.failures > 0 {
			g.generation++
		}
		g.failures = 0
		g.retryAt = time.Time{}
		return
	}
	g.failures = min(g.failures+1, len(delays))
	g.retryAt = now.Add(delays[g.failures-1])
	g.generation++
	slog.Warn("user search falling back to database", "retryAt", g.retryAt, "error", err)
}

var searchGate cooldown

func Search(ctx context.Context, term string, scope users.SearchScope, offset, limit int) ([]Hit, error) {
	return search(ctx, meiliconnect.GetClient(), &searchGate, term, scope, offset, limit, users.SearchNames)
}

type dbLookup func(context.Context, string, users.SearchScope, int, int) ([]users.SearchRow, error)

func search(ctx context.Context, client meilisearch.ServiceManager, gate *cooldown, term string, scope users.SearchScope, offset, limit int, fallback dbLookup) ([]Hit, error) {
	if client != nil {
		if generation, ok := gate.begin(time.Now()); ok {
			reqCtx, cancel := context.WithTimeout(ctx, 650*time.Millisecond)
			hits, err := indexSearch(reqCtx, client, term, scope, offset, limit)
			cancel()
			gate.finish(generation, err, ctx.Err() != nil, time.Now())
			if err == nil {
				return hits, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
	}
	rows, err := fallback(ctx, term, scope, offset, limit)
	if err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(rows))
	for _, row := range rows {
		hits = append(hits, makeDocument(row).Hit)
	}
	return hits, nil
}

func indexSearch(ctx context.Context, client meilisearch.ServiceManager, term string, scope users.SearchScope, offset, limit int) ([]Hit, error) {
	if scope == users.AdminIDSearch {
		var hit Hit
		err := client.Index(Index).GetDocument(ctx, term, &meilisearch.DocumentQuery{Fields: []string{"id", "username", "nickname"}}, &hit)
		var apiErr *meilisearch.Error
		if errors.As(err, &apiErr) && apiErr.HasCode(meilisearch.APIErrCodeDocumentNotFound) {
			return []Hit{}, nil
		}
		if err != nil {
			return nil, err
		}
		if hit.ID != term || hit.Username == "" {
			return nil, errors.New("invalid user search document")
		}
		return []Hit{hit}, nil
	}
	filter := ""
	if scope != users.AdminNameSearch {
		filter = "status.kind = normal"
		if scope == users.MentionSearch {
			filter = "status.kind IN [normal, suspended]"
		}
		filter += fmt.Sprintf(" OR (status.until > 0 AND status.until <= %d)", time.Now().UnixMilli())
	}
	result, err := client.Index(Index).Search(ctx, term, &meilisearch.SearchRequest{Filter: filter, Offset: int64(offset), Limit: int64(limit), AttributesToRetrieve: []string{"id", "username", "nickname"}})
	if err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(result.Hits))
	for _, raw := range result.Hits {
		var hit Hit
		if err = raw.Decode(&hit); err != nil {
			return nil, err
		}
		id, parseErr := strconv.ParseUint(hit.ID, 10, 64)
		if parseErr != nil || id == 0 || hit.Username == "" {
			return nil, errors.New("invalid user search document")
		}
		hits = append(hits, hit)
	}
	return hits, nil
}
