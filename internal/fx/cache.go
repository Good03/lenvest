package fx

import (
	"context"
	"sync"
	"time"
)

// Cache reuses fetched rates for TTL. When a refetch fails it returns the
// last good rates together with the error, so callers can still convert.
type Cache struct {
	Fetch func(context.Context) (Rates, error)
	TTL   time.Duration
	now   func() time.Time

	mu        sync.Mutex
	rates     Rates
	fetchedAt time.Time
}

func (c *Cache) Rates(ctx context.Context) (Rates, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	if !c.fetchedAt.IsZero() && now().Sub(c.fetchedAt) < c.TTL {
		return c.rates, nil
	}
	rates, err := c.Fetch(ctx)
	if err != nil {
		return c.rates, err
	}
	c.rates, c.fetchedAt = rates, now()
	return rates, nil
}
