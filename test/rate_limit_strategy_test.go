package test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/middlewares"

	"github.com/gin-gonic/gin"
)

func TestRateLimitFailCloseWhenRedisUnavailable(t *testing.T) {
	t.Setenv("RL_FAIL_OPEN_DEFAULT", "false")
	t.Setenv("RL_FAIL_OPEN_SCOPES", "")
	models.RDB = nil

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/rl", middlewares.RateLimitByIP("user_login", 10, time.Minute), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/rl", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected fail-close(429), got %d body=%s", w.Code, w.Body.String())
	}
}

func TestRateLimitFailOpenForConfiguredScope(t *testing.T) {
	t.Setenv("RL_FAIL_OPEN_DEFAULT", "false")
	t.Setenv("RL_FAIL_OPEN_SCOPES", "submit")
	models.RDB = nil

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/rl", middlewares.RateLimitByIP("submit", 10, time.Minute), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/rl", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected fail-open(200), got %d body=%s", w.Code, w.Body.String())
	}
}
