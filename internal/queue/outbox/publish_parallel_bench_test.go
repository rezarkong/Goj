package outbox

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/models"
)

func benchmarkPublishEvents(b *testing.B, workers int) {
	events := make([]models.OutboxEvent, 256)
	for i := 0; i < len(events); i++ {
		events[i] = models.OutboxEvent{ID: uint(i + 1), EventKey: "bench"}
	}
	var published int64
	publishFn := func(models.OutboxEvent) (bool, error) {
		time.Sleep(200 * time.Microsecond)
		atomic.AddInt64(&published, 1)
		return true, nil
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = publishEvents(context.Background(), events, workers, publishFn)
	}
}

func BenchmarkPublishEvents_Workers1(b *testing.B) {
	benchmarkPublishEvents(b, 1)
}

func BenchmarkPublishEvents_Workers4(b *testing.B) {
	benchmarkPublishEvents(b, 4)
}

func BenchmarkPublishEvents_Workers8(b *testing.B) {
	benchmarkPublishEvents(b, 8)
}
