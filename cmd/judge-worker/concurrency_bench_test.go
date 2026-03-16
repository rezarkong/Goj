package main

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func benchmarkProcessInParallel(b *testing.B, items, concurrency int) {
	values := make([]int, items)
	for i := 0; i < items; i++ {
		values[i] = i + 1
	}
	var sink int64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		processInParallel(values, concurrency, func(v int) {
			time.Sleep(200 * time.Microsecond)
			atomic.AddInt64(&sink, int64(v))
		})
	}
	runtime.KeepAlive(sink)
}

func BenchmarkProcessInParallel_1(b *testing.B) {
	benchmarkProcessInParallel(b, 256, 1)
}

func BenchmarkProcessInParallel_4(b *testing.B) {
	benchmarkProcessInParallel(b, 256, 4)
}

func BenchmarkProcessInParallel_8(b *testing.B) {
	benchmarkProcessInParallel(b, 256, 8)
}
