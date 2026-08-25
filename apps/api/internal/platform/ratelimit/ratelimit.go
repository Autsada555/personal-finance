package ratelimit

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type bucket struct {
	count int
	reset time.Time
}

type Limiter struct {
	mu       sync.Mutex
	buckets  map[string]bucket
	now      func() time.Time
	requests uint64
}

func New() *Limiter { return &Limiter{buckets: make(map[string]bucket), now: time.Now} }

func (l *Limiter) Allow(key string, limit int, window time.Duration) (bool, time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests++
	current, exists := l.buckets[key]
	if !exists || !current.reset.After(now) {
		current = bucket{reset: now.Add(window)}
	}
	if current.count >= limit {
		l.buckets[key] = current
		return false, current.reset.Sub(now)
	}
	current.count++
	l.buckets[key] = current
	if l.requests%1000 == 0 {
		for candidate, value := range l.buckets {
			if !value.reset.After(now) {
				delete(l.buckets, candidate)
			}
		}
	}
	return true, 0
}

func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit, window := 300, time.Minute
		switch c.Request.URL.Path {
		case "/api/v1/auth/login", "/api/v1/auth/register", "/api/v1/auth/forgot-password", "/api/v1/auth/reset-password":
			limit, window = 10, 15*time.Minute
		case "/api/v1/auth/refresh":
			limit, window = 60, 15*time.Minute
		}
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			host = c.Request.RemoteAddr
		}
		key := host + ":" + c.Request.Method + ":" + c.Request.URL.Path
		allowed, retry := l.Allow(key, limit, window)
		if !allowed {
			seconds := int(retry.Round(time.Second).Seconds())
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "RATE_LIMITED", "message": "Too many requests; try again later", "request_id": c.Writer.Header().Get("X-Request-ID")}})
			return
		}
		c.Next()
	}
}
