package notificationmail

import (
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestAtomicQuotas(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&State{}, &Quota{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 23, 59, 0, 0, time.UTC)
	for id := uint64(1); id <= 3; id++ {
		s := State{UserID: id, Pending: id, PendingUntil: now.Add(time.Minute * 5).UnixMilli(), Enabled: true}
		if err = db.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
		want := error(nil)
		if id == 3 {
			want = ErrLimit
		}
		if err = Reserve(db, s, now, 2, 1); !errors.Is(err, want) {
			t.Fatalf("id %d: %v", id, err)
		}
		if id == 1 && !errors.Is(Reserve(db, s, now, 2, 1), ErrLimit) {
			t.Fatal("personal limit")
		}
		if id == 3 && Reserve(db, s, now.Add(2*time.Minute), 2, 1) != nil {
			t.Fatal("UTC midnight")
		}
	}
}
