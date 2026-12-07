package usersearchservice

import (
	"context"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/meilisearch/meilisearch-go"
)

type acknowledgedTasks struct{ meilisearch.ServiceManager }

func (acknowledgedTasks) WaitForTask(context.Context, int64, time.Duration) (*meilisearch.Task, error) {
	return &meilisearch.Task{Status: meilisearch.TaskStatusSucceeded}, nil
}

type captureIndex struct {
	meilisearch.IndexManager
	docs       []document
	deleted    string
	afterFirst func()
}

func (c *captureIndex) AddDocuments(_ context.Context, docs any, _ *meilisearch.DocumentOptions) (*meilisearch.TaskInfo, error) {
	c.docs = append(c.docs, docs.([]document)...)
	if len(c.docs) == 1 {
		c.afterFirst()
	}
	return &meilisearch.TaskInfo{}, nil
}
func (c *captureIndex) DeleteDocument(_ context.Context, id string, _ *meilisearch.DocumentOptions) (*meilisearch.TaskInfo, error) {
	c.deleted = id
	return &meilisearch.TaskInfo{}, nil
}

func TestIncrementalSyncKeepsLatestAccountAndDeletesMissingDocuments(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&users.EntityComplete{}); err != nil {
		t.Fatal(err)
	}
	row := users.EntityComplete{Username: "sync_user_index_test", Nickname: "旧名"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&row) })
	idx := &captureIndex{afterFirst: func() {
		if err := db.Model(&row).Updates(map[string]any{"nickname": "新名", "restriction_status": users.RestrictionBanned}).Error; err != nil {
			t.Fatal(err)
		}
	}}
	w := taskWaiter{t.Context(), acknowledgedTasks{}}
	if err := syncCurrent(w, idx, row.Id); err != nil {
		t.Fatal(err)
	}
	if len(idx.docs) != 2 || idx.docs[1].Nickname != "新名" || idx.docs[1].Status.Kind != "banned" {
		t.Fatal(idx.docs)
	}
	if err := db.Delete(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := syncCurrent(w, idx, row.Id); err != nil || idx.deleted != idx.docs[1].ID {
		t.Fatal(idx.deleted, err)
	}
}
