package main

import "sync"

func processInParallel[T any](items []T, concurrency int, fn func(T)) {
	if len(items) == 0 {
		return
	}
	if concurrency <= 1 || len(items) == 1 {
		for _, item := range items {
			fn(item)
		}
		return
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, item := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(v T) {
			defer wg.Done()
			defer func() { <-sem }()
			fn(v)
		}(item)
	}
	wg.Wait()
}
