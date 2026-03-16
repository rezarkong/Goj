package worker

import (
	"sync"
	"time"

	"gin_gorm_oj/internal/domain/models"
)

type problemCacheEntry struct {
	problem    *models.ProblemBasic
	expiresAt  time.Time
	lastAccess time.Time
}

type ProblemCache struct {
	mu         sync.RWMutex
	items      map[string]problemCacheEntry
	ttl        time.Duration
	maxEntries int
}

func NewProblemCache(ttl time.Duration, maxEntries int) *ProblemCache {
	if ttl <= 0 || maxEntries <= 0 {
		return nil
	}
	return &ProblemCache{
		items:      make(map[string]problemCacheEntry, maxEntries),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

func (c *ProblemCache) Get(problemID string) (*models.ProblemBasic, bool) {
	if c == nil || problemID == "" {
		return nil, false
	}
	now := time.Now()
	c.mu.RLock()
	entry, ok := c.items[problemID]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if now.After(entry.expiresAt) {
		c.mu.Lock()
		delete(c.items, problemID)
		c.mu.Unlock()
		return nil, false
	}
	entry.lastAccess = now
	c.mu.Lock()
	if current, exists := c.items[problemID]; exists && current.expiresAt.Equal(entry.expiresAt) {
		current.lastAccess = now
		c.items[problemID] = current
	}
	c.mu.Unlock()
	return entry.problem, true
}

func (c *ProblemCache) Set(problemID string, problem *models.ProblemBasic) {
	if c == nil || problemID == "" || problem == nil {
		return
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= c.maxEntries {
		c.evictOneLocked(now)
	}
	c.items[problemID] = problemCacheEntry{
		problem:    problem,
		expiresAt:  now.Add(c.ttl),
		lastAccess: now,
	}
}

func (c *ProblemCache) evictOneLocked(now time.Time) {
	for k, v := range c.items {
		if now.After(v.expiresAt) {
			delete(c.items, k)
			return
		}
	}
	var oldestKey string
	var oldestTime time.Time
	for k, v := range c.items {
		if oldestKey == "" || v.lastAccess.Before(oldestTime) {
			oldestKey = k
			oldestTime = v.lastAccess
		}
	}
	if oldestKey != "" {
		delete(c.items, oldestKey)
	}
}
