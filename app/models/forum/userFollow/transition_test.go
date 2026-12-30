package userFollow

import (
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"testing"
)

func TestAtomicFollowTransition(t *testing.T) {
	db := dbconnect.Connect()
	models := []any{&Entity{}, &users.EntityComplete{}, &userStatistics.Entity{}}
	if err := db.Migrator().DropTable(models...); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]users.EntityComplete{{Id: 1, Username: "one"}, {Id: 2, Username: "two"}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := userStatistics.EnsureInitialized(1); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := SetFollowed(1, 2, true); err == nil || changed {
		t.Fatal("missing target statistics accepted")
	}
	if GetByUserId(1, 2).Id != 0 || userStatistics.Get(1).FollowingCount != 0 {
		t.Fatal("partial follow persisted")
	}
	if err := userStatistics.EnsureInitialized(2); err != nil {
		t.Fatal(err)
	}
	for _, want := range []uint{1, 0, 1} {
		results := make(chan bool, 8)
		for range cap(results) {
			go func() {
				name, changed, err := SetFollowed(1, 2, want == 1)
				if err != nil || name != "one" {
					t.Errorf("name=%s err=%v", name, err)
				}
				results <- changed
			}()
		}
		changes := 0
		for range cap(results) {
			if <-results {
				changes++
			}
		}
		if changes != 1 || GetByUserId(1, 2).Status != int(want) || userStatistics.Get(1).FollowingCount != want || userStatistics.Get(2).FollowerCount != want {
			t.Fatalf("want=%d transitions=%d", want, changes)
		}
	}
}
