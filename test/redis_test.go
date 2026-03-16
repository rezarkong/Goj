package test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()
var rdb = redis.NewClient(&redis.Options{
	Addr:     "127.0.0.1:6379",
	Password: "",
	DB:       0,
})

func TestRedisSet(t *testing.T) {
	rdb.Set(ctx, "key", "value", time.Second*10)
}
func TestRedisGet(t *testing.T) {
	result, err := rdb.Get(ctx, "key").Result()
	if err != nil {
		t.Error(err)
	}
	fmt.Println(result)
}
