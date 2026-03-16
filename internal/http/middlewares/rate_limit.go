package middlewares

import (
	"context"
	"fmt"
	"gin_gorm_oj/internal/platform/config"
	"gin_gorm_oj/internal/platform/metrics"
	"net/http"
	"strings"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/platform/helper"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

var rateLimitScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
	redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return current
`)

func RateLimitByIP(scope string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !allow(c, scope, "ip:"+clientIP(c), limit, window) {
			response.Error(c, http.StatusTooManyRequests, response.CodeTooManyRequests, "rate limit exceeded")
			return
		}
		c.Next()
	}
}

func RateLimitByUserOrIP(scope string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := "ip:" + clientIP(c)
		if userClaimRaw, ok := c.Get("user"); ok {
			if userClaim, ok := userClaimRaw.(*helper.UserClaims); ok && strings.TrimSpace(userClaim.Identity) != "" {
				identity = "user:" + userClaim.Identity
			}
		}
		if !allow(c, scope, identity, limit, window) {
			response.Error(c, http.StatusTooManyRequests, response.CodeTooManyRequests, "rate limit exceeded")
			return
		}
		c.Next()
	}
}

func allow(c *gin.Context, scope, identity string, limit int, window time.Duration) bool {
	failOpen := shouldFailOpen(scope)
	if limit <= 0 {
		return true
	}
	if models.RDB == nil {
		return failOpen
	}
	if window <= 0 {
		window = time.Minute
	}
	sec := int(window.Seconds())
	if sec < 1 {
		sec = 1
	}
	bucket := time.Now().Unix() / int64(sec)
	key := fmt.Sprintf("ratelimit:%s:%s:%d", scope, identity, bucket)

	ctx, cancel := contextTimeout(c)
	defer cancel()
	n, err := rateLimitScript.Run(ctx, models.RDB, []string{key}, sec).Int64()
	if err != nil {
		metricsRateLimit(scope, failOpen, "redis_error")
		return failOpen
	}
	if n <= int64(limit) {
		metricsRateLimit(scope, failOpen, "allow")
		return true
	}
	metricsRateLimit(scope, failOpen, "deny")
	return false
}

func shouldFailOpen(scope string) bool {
	defaultMode := config.GetBool("RL_FAIL_OPEN_DEFAULT", true)
	scope = strings.TrimSpace(scope)
	if scope == "" {
		return defaultMode
	}
	raw := strings.TrimSpace(config.GetString("RL_FAIL_OPEN_SCOPES", "submit"))
	if raw == "" {
		return defaultMode
	}
	for _, s := range strings.Split(raw, ",") {
		if strings.TrimSpace(s) == scope {
			return true
		}
	}
	return defaultMode
}

func metricsRateLimit(scope string, failOpen bool, result string) {
	mode := "fail_close"
	if failOpen {
		mode = "fail_open"
	}
	metrics.RateLimitDecisionTotal.WithLabelValues(scope, mode, result).Inc()
}

func contextTimeout(c *gin.Context) (context.Context, context.CancelFunc) {
	timeout := time.Duration(config.GetInt("RL_REDIS_TIMEOUT_MS", 100)) * time.Millisecond
	if timeout <= 0 {
		timeout = 100 * time.Millisecond
	}
	if c != nil && c.Request != nil {
		return context.WithTimeout(c.Request.Context(), timeout)
	}
	return context.WithTimeout(context.Background(), timeout)
}

func clientIP(c *gin.Context) string {
	ip := strings.TrimSpace(c.ClientIP())
	if ip == "" {
		ip = "unknown"
	}
	return ip
}

func EnvInt(key string, fallback int) int {
	return config.GetInt(key, fallback)
}
