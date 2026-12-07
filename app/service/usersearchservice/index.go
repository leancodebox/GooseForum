package usersearchservice

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/meiliconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/meilisearch/meilisearch-go"
	"gorm.io/gorm"
)

type taskWaiter struct {
	ctx    context.Context
	client meilisearch.ServiceManager
}

func (w taskWaiter) wait(info *meilisearch.TaskInfo, err error) error {
	if err != nil {
		return err
	}
	task, err := w.client.WaitForTask(w.ctx, info.TaskUID, 100*time.Millisecond)
	if err != nil {
		return err
	}
	if task.Status != meilisearch.TaskStatusSucceeded {
		return fmt.Errorf("Meilisearch task %d %s: %s", task.UID, task.Status, task.Error.Message)
	}
	return nil
}

func Rebuild(ctx context.Context) (int, error) {
	client := meiliconnect.GetClient()
	if client == nil {
		return 0, nil
	}
	w := taskWaiter{ctx, client}
	start := time.Now().Truncate(time.Second)
	temp := Index + "_build_" + strings.ToLower(rand.Text())
	if err := w.wait(client.CreateIndex(ctx, &meilisearch.IndexConfig{Uid: temp, PrimaryKey: "id"})); err != nil {
		return 0, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cw := taskWaiter{cleanup, client}
		if err := cw.wait(client.DeleteIndex(cleanup, temp)); err != nil {
			slog.Warn("user index cleanup failed", "index", temp, "error", err)
		}
	}()
	index := client.Index(temp)
	if err := w.wait(index.UpdateSettings(ctx, &meilisearch.Settings{SearchableAttributes: []string{"username", "nickname"}, FilterableAttributes: []string{"status.kind", "status.until"}, DisplayedAttributes: []string{"id", "username", "nickname"}})); err != nil {
		return 0, err
	}
	count, err := copyRows(w, index, time.Time{})
	if err != nil {
		return count, err
	}
	if _, err = client.GetIndex(ctx, Index); err != nil {
		var apiErr *meilisearch.Error
		if !errors.As(err, &apiErr) || !apiErr.HasCode(meilisearch.APIErrCodeIndexNotFound) {
			return count, err
		}
		if err = w.wait(client.CreateIndex(ctx, &meilisearch.IndexConfig{Uid: Index, PrimaryKey: "id"})); err != nil {
			return count, err
		}
	}
	if err = w.wait(client.SwapIndexes(ctx, []*meilisearch.SwapIndexesParams{{Indexes: []string{temp, Index}}})); err != nil {
		return count, err
	}
	// Replay changes committed while the staging index was being built.
	_, err = copyRows(w, client.Index(Index), start)
	return count, err
}

func copyRows(w taskWaiter, index meilisearch.IndexManager, since time.Time) (int, error) {
	var after uint64
	count := 0
	for {
		rows, err := users.SearchIndexBatch(w.ctx, after, since)
		if err != nil || len(rows) == 0 {
			return count, err
		}
		if since.IsZero() {
			docs := make([]document, 0, len(rows))
			for _, row := range rows {
				docs = append(docs, makeDocument(row))
			}
			if err := w.wait(index.AddDocuments(w.ctx, docs, nil)); err != nil {
				return count, err
			}
		} else {
			for _, row := range rows {
				if err := syncCurrent(w, index, row.Id); err != nil {
					return count, err
				}
			}
		}

		count += len(rows)
		after = rows[len(rows)-1].Id
	}
}

// Sync runs after the database write. Only the rebuild command may create the index.
func Sync(id uint64) {
	client := meiliconnect.GetClient()
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := syncOne(ctx, client, id); err != nil {
		slog.Warn("user search index update failed", "userId", id, "error", err)
	}
}

func syncOne(ctx context.Context, client meilisearch.ServiceManager, id uint64) error {
	if _, err := client.GetIndex(ctx, Index); err != nil {
		return err
	}
	return syncCurrent(taskWaiter{ctx, client}, client.Index(Index), id)
}

// Re-read after acknowledgement so a slower publisher cannot leave an older
// account state behind a concurrently acknowledged update from another process.
func syncCurrent(w taskWaiter, index meilisearch.IndexManager, id uint64) error {
	read := func() (document, error) {
		row, err := users.SearchIndexRow(w.ctx, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return document{}, nil
		}
		if err != nil {
			return document{}, err
		}
		if row.DeletedAt.Valid {
			return document{}, nil
		}
		return makeDocument(row), nil
	}
	current, err := read()
	if err != nil {
		return err
	}
	for {
		if current.ID == "" {
			err = w.wait(index.DeleteDocument(w.ctx, strconv.FormatUint(id, 10), nil))
		} else {
			err = w.wait(index.AddDocuments(w.ctx, []document{current}, nil))
		}
		if err != nil {
			return err
		}
		latest, readErr := read()
		if readErr != nil {
			return readErr
		}
		if latest == current {
			return nil
		}
		current = latest
	}
}
