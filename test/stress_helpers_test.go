//go:build stress

package test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/models"

	"github.com/redis/go-redis/v9"
)

func setupStressRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := getenv("REDIS_ADDR", "127.0.0.1:6379")
	password := os.Getenv("REDIS_PASSWORD")
	db := getenvInt("REDIS_DB", 0)
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("skip stress test: redis not available at %s, err=%v", addr, err)
	}
	models.RDB = rdb
	t.Cleanup(func() {
		_ = rdb.Close()
	})
	return rdb
}

func getenv(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func getenvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
