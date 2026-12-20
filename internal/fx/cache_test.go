package fx

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCacheReusesRatesAndKeepsThemAfterAFailure(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	calls := 0
	var fail error
	cache := &Cache{TTL: time.Hour, now: func() time.Time { return now }, Fetch: func(context.Context) (Rates, error) {
		calls++
		if fail != nil {
			return Rates{}, fail
		}
		return Rates{Date: now}, nil
	}}
	ctx := context.Background()
	first, _ := cache.Rates(ctx)
	cache.Rates(ctx)
	if calls != 1 {
		t.Fatalf("fetched %d times within the TTL", calls)
	}
	now = now.Add(2 * time.Hour)
	fail = errors.New("offline")
	stale, err := cache.Rates(ctx)
	if calls != 2 || err == nil || !stale.Date.Equal(first.Date) {
		t.Fatalf("expected a refetch error with the cached rates, got %v, %v after %d calls", stale.Date, err, calls)
	}
	fail = nil
	if _, err := cache.Rates(ctx); err != nil || calls != 3 {
		t.Fatalf("did not recover after the failure: %v, %d calls", err, calls)
	}
}
