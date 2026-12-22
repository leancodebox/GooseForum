package notificationmail

import (
	"errors"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
)

func TestClaimOwnership(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&State{}); err != nil {
		t.Fatal(err)
	}
	s := State{UserID: 42, Enabled: true, Revision: 1}
	if err := db.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&s) })
	now := time.Now()
	stale := s
	if err := Claim(&s, now); err != nil {
		t.Fatal(err)
	}
	if err := Claim(&stale, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate claim: %v", err)
	}
	replacement := s
	if err := Claim(&replacement, now.Add(claimDuration)); err != nil {
		t.Fatal(err)
	}
	if err := Finish(s, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("old task released replacement: %v", err)
	}
	if err := Finish(replacement, false); err != nil {
		t.Fatal(err)
	}
	next, err := Get(s.UserID)
	if err != nil || next.PendingUntil != 0 || next.Pending != replacement.Pending {
		t.Fatalf("release: %+v %v", next, err)
	}
	if err := Claim(&next, now.Add(claimDuration)); err != nil {
		t.Fatal(err)
	}
	if next.Pending == replacement.Pending {
		t.Fatal("claim reused after release")
	}
}

func TestQuotaLastSlot(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Quota{}); err != nil {
		t.Fatal(err)
	}
	const day = "2026-02-01"
	t.Cleanup(func() { db.Delete(&Quota{}, "day = ?", day) })
	const workers = 16
	results := make(chan error, workers)
	for range workers {
		go func() { results <- reserve(day, 0, 1) }()
	}
	winners := 0
	for range workers {
		if err := <-results; err == nil {
			winners++
		} else if !errors.Is(err, ErrLimit) {
			t.Error(err)
		}
	}
	if winners != 1 {
		t.Fatalf("expected one winner, got %d", winners)
	}
}

func TestAtomicQuotas(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&State{}, &Quota{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 23, 59, 0, 0, time.UTC)
	t.Cleanup(func() {
		db.Delete(&State{}, "user_id IN ?", []uint64{1, 2, 3})
		db.Delete(&Quota{}, "day IN ?", []string{"2026-01-01", "2026-01-02"})
	})
	for id := uint64(1); id <= 3; id++ {
		s := State{UserID: id, Pending: id, PendingUntil: now.Add(time.Minute * 5).UnixMilli(), Enabled: true}
		if err := db.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
		want := error(nil)
		if id == 3 {
			want = ErrLimit
		}
		if err := Reserve(s, now, 2, 1); !errors.Is(err, want) {
			t.Fatalf("id %d: %v", id, err)
		}
		if id == 1 && !errors.Is(Reserve(s, now, 2, 1), ErrLimit) {
			t.Fatal("personal limit")
		}
		if id == 3 && Reserve(s, now.Add(2*time.Minute), 2, 1) != nil {
			t.Fatal("UTC midnight")
		}
	}
	if used, err := Usage(now); err != nil || used != 2 {
		t.Fatalf("site quota: %d %v", used, err)
	}
	var q Quota
	if err := db.Where("day = ? AND user_id = ?", now.Format(time.DateOnly), 3).First(&q).Error; err != nil || q.Used != 1 {
		t.Fatalf("expected consumed user slot on site limit: %+v %v", q, err)
	}
}
