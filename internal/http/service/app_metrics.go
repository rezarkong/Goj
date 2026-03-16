package service

import (
	"fmt"
	"net/http"
	"runtime"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/queue/judge/queue"

	"github.com/gin-gonic/gin"
)

// GetAppMetrics
// @Tags 管理员私有
// @Summary 获取应用基础指标（Prometheus text）
// @Param token header string true "token"
// @Success 200 {string} string "metrics"
// @Router /metrics/app [get]
func GetAppMetrics(c *gin.Context) {
	stream := judgequeue.StreamName()
	dlq := judgequeue.DLQStreamName()
	streamLen := int64(0)
	dlqLen := int64(0)
	outboxPending := int64(0)
	outboxPublishing := int64(0)
	if models.RDB != nil {
		if n, err := models.RDB.XLen(c.Request.Context(), stream).Result(); err == nil {
			streamLen = n
		}
		if n, err := models.RDB.XLen(c.Request.Context(), dlq).Result(); err == nil {
			dlqLen = n
		}
	}
	_ = models.DB.Model(&models.OutboxEvent{}).Where("status = ?", models.OutboxStatusPending).Count(&outboxPending).Error
	_ = models.DB.Model(&models.OutboxEvent{}).Where("status = ?", models.OutboxStatusPublishing).Count(&outboxPublishing).Error

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	now := time.Now().Unix()

	body := ""
	body += fmt.Sprintf("app_unix_time %d\n", now)
	body += fmt.Sprintf("app_goroutines %d\n", runtime.NumGoroutine())
	body += fmt.Sprintf("app_heap_alloc_bytes %d\n", m.HeapAlloc)
	body += fmt.Sprintf("app_judge_stream_length %d\n", streamLen)
	body += fmt.Sprintf("app_judge_dlq_length %d\n", dlqLen)
	body += fmt.Sprintf("app_outbox_pending_total %d\n", outboxPending)
	body += fmt.Sprintf("app_outbox_publishing_total %d\n", outboxPublishing)

	c.Data(http.StatusOK, "text/plain; version=0.0.4", []byte(body))
}
