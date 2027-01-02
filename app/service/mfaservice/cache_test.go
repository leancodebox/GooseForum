package mfaservice

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestBudgetUpdatesPreserveDeadline(t *testing.T) {
	if err := budgets.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = budgets.Clear(context.Background()) })
	const originalTTL = 200 * time.Millisecond
	if err := budgets.Set(t.Context(), "user:12345", budget{Attempts: 1}, originalTTL); err != nil {
		t.Fatal(err)
	}
	if !allow(t.Context(), 12345, "192.0.2.100") {
		t.Fatal("allowed attempt rejected")
	}
	item, found, err := budgets.Get(t.Context(), "user:12345")
	if err != nil || !found || item.Attempts != 2 {
		t.Fatalf("counter after update: %+v found=%v error=%v", item, found, err)
	}
	time.Sleep(originalTTL)
	if _, found, err := budgets.Get(t.Context(), "user:12345"); err != nil || found {
		t.Fatalf("update extended budget: found=%v err=%v", found, err)
	}
}

func TestBusyChallengeCannotBeConsumedConcurrently(t *testing.T) {
	token, err := random()
	if err != nil {
		t.Fatal(err)
	}
	raw := userStateKey(12345) + token
	c, _ := testContext(&http.Cookie{Name: challengeCookie, Value: raw})
	item := challenge{UserID: 12345, IP: c.ClientIP(), UA: c.Request.UserAgent(), Attempts: 1, Busy: true, Expires: time.Now().Add(time.Minute)}
	if err := challenges.Set(t.Context(), raw, item, time.Minute); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = challenges.Delete(context.Background(), raw) })
	if _, err := Login(c, "123456"); err == nil {
		t.Fatal("busy challenge accepted")
	}
	after, found, err := challenges.Get(t.Context(), raw)
	if err != nil || !found || !after.Busy || after.Attempts != item.Attempts || !after.Expires.Equal(item.Expires) {
		t.Fatalf("rejected concurrent request changed challenge: %+v found=%v error=%v", after, found, err)
	}
}
