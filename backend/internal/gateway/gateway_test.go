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
func TestMicros(t *testing.T) {
	if micros("12.345678") != 12345678 {
		t.Fatal(micros("12.345678"))
	}
}
