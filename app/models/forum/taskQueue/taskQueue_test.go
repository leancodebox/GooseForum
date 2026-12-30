package taskQueue

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
)

func TestEntityJSONDoesNotExposeTaskPayload(t *testing.T) {
	encoded, err := json.Marshal(Entity{Id: 1, Type: "activation", TaskJson: `{"token":"secret"}`})
	if err != nil {
		t.Fatalf("marshal task entity: %v", err)
	}
	if strings.Contains(string(encoded), "secret") || strings.Contains(string(encoded), "taskJson") {
		t.Fatalf("task payload leaked through JSON: %s", encoded)
	}
}

func TestClaimOnlyMovesPendingTaskOnce(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatalf("migrate task queue: %v", err)
	}
	typeValue := "claim-test-" + time.Now().Format("150405.000000000")
	task := &Entity{Type: typeValue, Status: StatusPending, TaskJson: `{}`}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}
	t.Cleanup(func() { db.Delete(&Entity{}, task.Id) })

	claimed, err := Claim(task)
	if err != nil || !claimed {
		t.Fatalf("first Claim() = claimed %v, err %v; want true, nil", claimed, err)
	}
	claimed, err = Claim(task)
	if err != nil || claimed {
		t.Fatalf("second Claim() = claimed %v, err %v; want false, nil", claimed, err)
	}
}

func TestRetryOnlyRequeuesFailedMatchingTask(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatalf("migrate task queue: %v", err)
	}
	task := &Entity{Type: "registration_invitation", Status: StatusFailed, RetryCount: 3, TaskJson: `{}`, LastError: "smtp"}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("create failed task: %v", err)
	}
	t.Cleanup(func() { db.Delete(&Entity{}, task.Id) })
	retried, err := Retry(task.Id, "registration_invitation")
	if err != nil || !retried {
		t.Fatalf("Retry() = %v, %v; want true, nil", retried, err)
	}
	var got Entity
	if err := db.First(&got, task.Id).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if got.Status != StatusPending || got.RetryCount != 0 || got.LastError != "" {
		t.Fatalf("retried task = %+v", got)
	}
	if retried, err := Retry(task.Id, "registration_invitation"); err != nil || retried {
		t.Fatalf("second Retry() = %v, %v; want false, nil", retried, err)
	}
}
func TestRetryIsNotImmediatelyAvailableToAnotherWorker(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	tasks := []Entity{{Type: "activation"}, {Type: "reset_password"}}
	if err := db.Create(&tasks).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&tasks) })
	stale := tasks[0]
	if ok, err := Claim(&stale); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := UpdateStatus(stale.Id, StatusRetrying, errors.New("smtp")); err != nil {
		t.Fatal(err)
	}
	var retry Entity
	if err := db.First(&retry, stale.Id).Error; err != nil || retry.RetryCount != 1 || retry.LastError != "smtp" {
		t.Fatal(retry, err)
	}
	if ok, err := Claim(&retry); err != nil || ok {
		t.Fatal(ok, err)
	}
	list, err := GetPendingTasks(1)
	if err != nil || len(list) != 1 || list[0].Id != tasks[1].Id {
		t.Fatal(list, err)
	}
	if err := db.Model(&retry).Update("processed_at", time.Now().Add(-2*retryInterval)).Error; err != nil {
		t.Fatal(err)
	}
	if ok, err := Claim(&stale); err != nil || ok {
		t.Fatal(ok, err)
	}
	list, err = GetPendingTasks(1)
	if err != nil || len(list) != 1 || list[0].Id != retry.Id {
		t.Fatal(list, err)
	}
	if ok, err := Claim(&retry); err != nil || !ok {
		t.Fatal(ok, err)
	}
}
