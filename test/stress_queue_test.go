//go:build stress

package test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gin_gorm_oj/internal/queue/judge/queue"
)

func TestStressQueueEnqueueParallel(t *testing.T) {
	if getenv("RUN_STRESS", "") != "1" {
		t.Skip("set RUN_STRESS=1 to run stress tests")
	}
	rdb := setupStressRedis(t)
	ctx := context.Background()
	stream := judgequeue.StreamName()
	_ = rdb.Del(ctx, stream).Err()
	t.Cleanup(func() {
		_ = rdb.Del(ctx, stream).Err()
	})

	workers := getenvInt("STRESS_QUEUE_WORKERS", 50)
	perWorker := getenvInt("STRESS_QUEUE_PER_WORKER", 200)
	total := workers * perWorker

	start := time.Now()
	var success int64
	var failed int64
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				task := judgequeue.SubmitTask{
					SubmitID:     fmt.Sprintf("stress-submit-%d-%d", i, j),
					ProblemID:    "stress-problem",
					UserIdentity: "stress-user",
					CodeBase64:   "cGFja2FnZSBtYWluCg==",
					Attempt:      1,
				}
				if err := judgequeue.Enqueue(ctx, task); err != nil {
					atomic.AddInt64(&failed, 1)
					continue
				}
				atomic.AddInt64(&success, 1)
			}
		}()
	}
	wg.Wait()
	cost := time.Since(start)

	if failed > 0 {
		t.Fatalf("enqueue failed=%d success=%d", failed, success)
	}
	if int(success) != total {
		t.Fatalf("unexpected success count: got=%d want=%d", success, total)
	}
	xlen, err := rdb.XLen(ctx, stream).Result()
	if err != nil {
		t.Fatalf("xlen failed: %v", err)
	}
	if xlen < int64(total) {
		t.Fatalf("stream length too small: got=%d want>=%d", xlen, total)
	}
	t.Logf("queue stress done: total=%d cost=%s qps=%.2f", total, cost, float64(total)/cost.Seconds())
}
