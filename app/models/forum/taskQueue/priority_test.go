package taskQueue

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"testing"
)

func TestTransactionMailPrecedesDigest(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	tasks := []Entity{{Type: InteractionDigest}, {Type: "reset_password", Status: StatusRetrying}, {Type: "activation"}}
	if err := db.Create(&tasks).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&tasks) })
	got, err := GetPendingTasks(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Id != tasks[1].Id || got[1].Id != tasks[2].Id {
		t.Fatalf("wrong order: %+v", got)
	}
}
