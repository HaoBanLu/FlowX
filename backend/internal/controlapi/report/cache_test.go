package report

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestResultCacheReusesUntilExpiry(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	c := newResultCache(15 * time.Second)
	c.now = func() time.Time { return now }
	calls := 0
	load := func() (any, error) { calls++; return calls, nil }

	if v, _ := c.get("k", load); v != 1 {
		t.Fatalf("first = %v", v)
	}
	now = now.Add(14 * time.Second)
	if v, _ := c.get("k", load); v != 1 {
		t.Fatalf("cached = %v", v)
	}
	now = now.Add(2 * time.Second)
	if v, _ := c.get("k", load); v != 2 {
		t.Fatalf("expired = %v", v)
	}
}

func TestResultCacheSharesConcurrentLoad(t *testing.T) {
	c := newResultCache(time.Minute)
	var calls atomic.Int32
	release := make(chan struct{})
	load := func() (any, error) { calls.Add(1); <-release; return "ok", nil }

	var wg sync.WaitGroup
	results := make([]any, 20)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i], _ = c.get("k", load) }()
	}
	for calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("loads = %d", calls.Load())
	}
	for i, v := range results {
		if v != "ok" {
			t.Fatalf("result %d = %v", i, v)
		}
	}
}

func TestResultCacheDoesNotKeepErrors(t *testing.T) {
	c := newResultCache(time.Minute)
	if _, err := c.get("k", func() (any, error) { return nil, errors.New("down") }); err == nil {
		t.Fatal("expected error")
	}
	if v, err := c.get("k", func() (any, error) { return "ok", nil }); err != nil || v != "ok" {
		t.Fatalf("retry = %v, %v", v, err)
	}
}

func TestResultCacheBoundsEntries(t *testing.T) {
	c := newResultCache(time.Minute)
	for i := 0; i < maxCacheEntries+10; i++ {
		_, _ = c.get(time.Duration(i).String(), func() (any, error) { return i, nil })
	}
	if len(c.entries) > maxCacheEntries {
		t.Fatalf("entries = %d", len(c.entries))
	}
}
