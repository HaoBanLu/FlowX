package gateway

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestClientIPOnlyTrustsPrivatePeer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "http://x", nil)
	c.Request.RemoteAddr = "172.18.0.2:1234"
	c.Request.Header.Set("X-Forwarded-For", "203.0.113.8, 172.18.0.2")
	if got := clientIP(c); got != "203.0.113.8" {
		t.Fatalf("got %s", got)
	}
	c.Request.RemoteAddr = "8.8.8.8:1234"
	if got := clientIP(c); got != "8.8.8.8" {
		t.Fatalf("trusted public peer: %s", got)
	}
}
func TestRiskScoring(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "http://x", nil)
	c.Request.Header.Set("User-Agent", "curl/8.0")
	if riskScore(c, "127.0.0.1") < 45 {
		t.Fatal("bot was not scored")
	}
}
func TestOverflowUsesLowerPriceCustomer(t *testing.T) {
	high, low := "high", "low"
	customers := []customerSnap{
		{ID: high, Links: []productSnap{{ID: "p1", URL: "https://a.example"}}},
		{ID: low, Links: []productSnap{{ID: "p2", URL: "https://b.example"}}},
	}
	if isOverflow(customers, promoSnap{}, high) {
		t.Fatal("first customer should not overflow")
	}
	if !isOverflow(customers, promoSnap{}, low) {
		t.Fatal("lower price customer should be overflow")
	}
	if isOverflow(customers, promoSnap{AllowCustomers: map[string]bool{low: true}}, low) {
		t.Fatal("allowlist first customer should not overflow")
	}
}

func TestLookupKeyAndBeijingDay(t *testing.T) {
	if lookupKey("A.Example.com", 8443, "/fx/ab") != "a.example.com:8443/fx/ab" {
		t.Fatal(lookupKey("A.Example.com", 8443, "/fx/ab"))
	}
	host, port := splitHostPort("localhost:8088")
	if host != "localhost" || port != 8088 {
		t.Fatalf("%s %d", host, port)
	}
	t.Setenv("FLOWX_ENV", "development")
	if devHostAlias("127.0.0.1") != "localhost" {
		t.Fatal(devHostAlias("127.0.0.1"))
	}
}
