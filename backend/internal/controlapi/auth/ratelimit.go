package auth

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimit bounds abusive administrative requests per authenticated user.
// It is deliberately local and fail-open; the load balancer remains the first DDoS boundary.
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	type bucket struct {
		start time.Time
		count int
	}
	var mu sync.Mutex
	buckets := map[string]bucket{}
	return func(c *gin.Context) {
		key := c.ClientIP()
		if u := CurrentUser(c); u.ID.String() != "00000000-0000-0000-0000-000000000000" {
			key = u.ID.String()
		}
		now := time.Now()
		mu.Lock()
		b := buckets[key]
		if b.start.IsZero() || now.Sub(b.start) >= window {
			b = bucket{start: now}
		}
		b.count++
		buckets[key] = b
		over := b.count > limit
		if len(buckets) > 10000 {
			for k, v := range buckets {
				if now.Sub(v.start) > 2*window {
					delete(buckets, k)
				}
			}
		}
		mu.Unlock()
		if over {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"code": "RATE_LIMITED"})
			return
		}
		c.Next()
	}
}
