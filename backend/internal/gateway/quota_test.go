package gateway

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func TestQuotaAndVisitsDeniesWhenValkeyUnavailable(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	defer rdb.Close()
	s := &Service{redis: rdb}
	if allowed, visits := s.quotaAndVisits(context.Background(), Link{}, "fx:quota:test", "fx:freq:test"); allowed || visits != 0 {
		t.Fatalf("allowed=%v visits=%d", allowed, visits)
	}
}

func TestQuotaAndVisitsAgainstValkey(t *testing.T) {
	addr := os.Getenv("FLOWX_TEST_VALKEY_ADDR")
	if addr == "" {
		t.Skip("FLOWX_TEST_VALKEY_ADDR is not set")
	}
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	id := uuid.NewString()
	quotaKey, freqKey := "fx:test:quota:"+id, "fx:test:freq:"+id
	defer rdb.Del(ctx, quotaKey, freqKey)
	if err := rdb.Set(ctx, freqKey, 21, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	s := &Service{redis: rdb}
	link := Link{DailyClickCap: 2}

	for i := 1; i <= 2; i++ {
		allowed, visits := s.quotaAndVisits(ctx, link, quotaKey, freqKey)
		if !allowed || visits != 21 {
			t.Fatalf("click %d: allowed=%v visits=%d", i, allowed, visits)
		}
	}
	if allowed, _ := s.quotaAndVisits(ctx, link, quotaKey, freqKey); allowed {
		t.Fatal("third click should exceed the daily cap")
	}
	if clicks, _ := rdb.HGet(ctx, quotaKey, "clicks").Int(); clicks != 2 {
		t.Fatalf("reserved clicks = %d", clicks)
	}
	freshQuotaKey := "fx:test:quota:" + uuid.NewString()
	defer rdb.Del(ctx, freshQuotaKey)
	if allowed, visits := s.quotaAndVisits(ctx, link, freshQuotaKey, "fx:test:freq:missing"); !allowed || visits != 0 {
		t.Fatalf("new subject: allowed=%v visits=%d", allowed, visits)
	}
}
