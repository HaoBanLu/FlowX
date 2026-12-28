package report

import (
	"sync"
	"time"
)

const maxCacheEntries = 1024

// resultCache keeps successful results for a short TTL and lets concurrent callers of the same key share one load.
type resultCache struct {
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]*cacheEntry
}

type cacheEntry struct {
	done    chan struct{}
	expires time.Time
	value   any
	err     error
}

func newResultCache(ttl time.Duration) *resultCache {
	return &resultCache{ttl: ttl, now: time.Now, entries: map[string]*cacheEntry{}}
}

func (c *resultCache) get(key string, load func() (any, error)) (any, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok {
		select {
		case <-e.done:
			if c.now().Before(e.expires) {
				c.mu.Unlock()
				return e.value, nil
			}
		default:
			c.mu.Unlock()
			<-e.done
			return e.value, e.err
		}
	}
	if len(c.entries) >= maxCacheEntries {
		c.pruneLocked()
	}
	e := &cacheEntry{done: make(chan struct{})}
	c.entries[key] = e
	c.mu.Unlock()

	e.value, e.err = load()
	e.expires = c.now().Add(c.ttl)
	close(e.done)
	if e.err != nil {
		c.mu.Lock()
		if c.entries[key] == e {
			delete(c.entries, key)
		}
		c.mu.Unlock()
	}
	return e.value, e.err
}

func (c *resultCache) pruneLocked() {
	now := c.now()
	for key, e := range c.entries {
		select {
		case <-e.done:
			if !now.Before(e.expires) {
				delete(c.entries, key)
			}
		default:
		}
	}
	if len(c.entries) < maxCacheEntries {
		return
	}
	for key, e := range c.entries {
		select {
		case <-e.done:
			delete(c.entries, key)
		default:
		}
	}
}
