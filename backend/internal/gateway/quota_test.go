package gateway

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func TestPickCustomerDeniesWhenValkeyUnavailable(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	defer rdb.Close()
	s := &Service{redis: rdb}
	cust, seq, billed := s.pickCustomer(context.Background(), []customerSnap{{ID: uuid.NewString(), Quota: 3}}, promoSnap{}, "abcdabcdabcdabcdabcdabcdabcdabcd", "20261230")
	if cust.ID != "" || seq != 0 || billed {
		t.Fatalf("cust=%s seq=%d billed=%v", cust.ID, seq, billed)
	}
}

func TestPickCustomerHighPriceThenOverflow(t *testing.T) {
	addr := os.Getenv("FLOWX_TEST_VALKEY_ADDR")
	if addr == "" {
		t.Skip("FLOWX_TEST_VALKEY_ADDR is not set")
	}
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	high, low := uuid.NewString(), uuid.NewString()
	ipHash := uuid.NewString()[:32]
	day := "20990101"
	s := &Service{redis: rdb}
	customers := []customerSnap{{ID: high, Quota: 2, DailyIPCap: 0}, {ID: low, Quota: 2, DailyIPCap: 0}}
	defer rdb.Del(ctx, "fx:ipday:"+day+":"+ipHash, "fx:ipcap:"+day+":"+high, "fx:ipcap:"+day+":"+low)
	for i := 1; i <= 2; i++ {
		cust, seq, billed := s.pickCustomer(ctx, customers, promoSnap{}, ipHash, day)
		if cust.ID != high || seq != i {
			t.Fatalf("open %d: id=%s seq=%d", i, cust.ID, seq)
		}
		if billed != (i == 1) {
			t.Fatalf("open %d billed=%v", i, billed)
		}
	}
	cust, seq, billed := s.pickCustomer(ctx, customers, promoSnap{}, ipHash, day)
	if cust.ID != low || seq != 1 || !billed {
		t.Fatalf("overflow: id=%s seq=%d billed=%v", cust.ID, seq, billed)
	}
}

func TestBeijingDayUsesShanghai(t *testing.T) {
	utc := time.Date(2026, 12, 29, 16, 30, 0, 0, time.UTC)
	if beijingDay(utc) != "20261230" {
		t.Fatal(beijingDay(utc))
	}
}
