//go:build stress

package test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gin_gorm_oj/internal/http/middlewares"

	"github.com/gin-gonic/gin"
)

func TestStressRateLimitParallel(t *testing.T) {
	if getenv("RUN_STRESS", "") != "1" {
		t.Skip("set RUN_STRESS=1 to run stress tests")
	}
	_ = setupStressRedis(t)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	limit := getenvInt("STRESS_RL_LIMIT", 1000)
	workers := getenvInt("STRESS_RL_WORKERS", 40)
	perWorker := getenvInt("STRESS_RL_PER_WORKER", 80)
	r.GET("/rl", middlewares.RateLimitByIP("stress_rl", limit, time.Minute), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	var okCount int64
	var limitedCount int64
	var otherErr int64
	total := workers * perWorker
	start := time.Now()

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				req := httptest.NewRequest(http.MethodGet, "/rl", nil)
				req.RemoteAddr = "10.10.10.10:12345"
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				switch w.Code {
				case http.StatusOK:
					atomic.AddInt64(&okCount, 1)
				case http.StatusTooManyRequests:
					atomic.AddInt64(&limitedCount, 1)
				default:
					atomic.AddInt64(&otherErr, 1)
				}
			}
		}()
	}
	wg.Wait()
	cost := time.Since(start)

	if otherErr > 0 {
		t.Fatalf("unexpected status count=%d", otherErr)
	}
	if okCount > int64(limit) {
		t.Fatalf("ok requests exceeded limit: ok=%d limit=%d", okCount, limit)
	}
	if int(okCount+limitedCount) != total {
		t.Fatalf("count mismatch: ok=%d limited=%d total=%d", okCount, limitedCount, total)
	}
	t.Logf("rate-limit stress done: total=%d ok=%d limited=%d cost=%s qps=%.2f", total, okCount, limitedCount, cost, float64(total)/cost.Seconds())
}
