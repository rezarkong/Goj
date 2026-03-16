package service

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/http/response"
	"gin_gorm_oj/internal/platform/metrics"
	"gin_gorm_oj/internal/queue/judge/queue"

	"github.com/gin-gonic/gin"
)

// GetQueueMetrics
// @Tags 管理员私有
// @Summary 获取判题队列指标
// @Param token header string true "token"
// @Success 200 {string} json "{"code":200,"data":""}"
// @Router /metrics/queue [get]
func GetQueueMetrics(c *gin.Context) {
	ctx := c.Request.Context()
	stream := judgequeue.StreamName()
	group := judgequeue.GroupName()
	dlq := judgequeue.DLQStreamName()

	streamInfo, err := models.RDB.XInfoStream(ctx, stream).Result()
	if err != nil && !isNoSuchKeyErr(err) {
		response.Error(c, http.StatusInternalServerError, response.CodeRedisError, "query stream info failed")
		return
	}
	groupsInfo, err := models.RDB.XInfoGroups(ctx, stream).Result()
	if err != nil && !isNoSuchKeyErr(err) {
		response.Error(c, http.StatusInternalServerError, response.CodeRedisError, "query group info failed")
		return
	}
	pendingInfo, err := models.RDB.XPending(ctx, stream, group).Result()
	if err != nil && !isNoSuchKeyErr(err) && !isNoGroupErr(err) {
		response.Error(c, http.StatusInternalServerError, response.CodeRedisError, "query pending info failed")
		return
	}

	streamLength := int64(0)
	streamGroups := int64(0)
	lastGeneratedID := ""
	if streamInfo != nil {
		streamLength = streamInfo.Length
		streamGroups = streamInfo.Groups
		lastGeneratedID = streamInfo.LastGeneratedID
	}

	groupStats := make([]map[string]interface{}, 0, len(groupsInfo))
	for _, gi := range groupsInfo {
		groupStats = append(groupStats, map[string]interface{}{
			"name":              gi.Name,
			"consumers":         gi.Consumers,
			"pending":           gi.Pending,
			"last_delivered_id": gi.LastDeliveredID,
			"lag":               gi.Lag,
		})
	}

	pendingTotal := int64(0)
	pendingLower := ""
	pendingUpper := ""
	pendingByConsumer := map[string]int64{}
	if pendingInfo != nil {
		pendingTotal = pendingInfo.Count
		pendingLower = pendingInfo.Lower
		pendingUpper = pendingInfo.Higher
		pendingByConsumer = pendingInfo.Consumers
	}
	dlqLength, _ := models.RDB.XLen(ctx, dlq).Result()
	backlogAgeSec := computeBacklogAgeSeconds(ctx, stream)
	metrics.JudgeQueueBacklogAgeSeconds.Set(backlogAgeSec)
	var outboxPending int64
	_ = models.DB.Model(&models.OutboxEvent{}).Where("status = ?", models.OutboxStatusPending).Count(&outboxPending).Error

	response.Success(c, map[string]interface{}{
		"stream": map[string]interface{}{
			"name":              stream,
			"length":            streamLength,
			"groups":            streamGroups,
			"last_generated_id": lastGeneratedID,
		},
		"group": map[string]interface{}{
			"name":                group,
			"pending_total":       pendingTotal,
			"pending_lower_id":    pendingLower,
			"pending_upper_id":    pendingUpper,
			"pending_by_consumer": pendingByConsumer,
		},
		"reliability": map[string]interface{}{
			"dlq_stream":          dlq,
			"dlq_length":          dlqLength,
			"outbox_pending":      outboxPending,
			"backlog_age_seconds": backlogAgeSec,
		},
		"groups": groupStats,
	})
}

func computeBacklogAgeSeconds(ctx context.Context, stream string) float64 {
	msgs, err := models.RDB.XRangeN(ctx, stream, "-", "+", 1).Result()
	if err != nil || len(msgs) == 0 {
		return 0
	}
	parts := strings.SplitN(msgs[0].ID, "-", 2)
	if len(parts) < 1 {
		return 0
	}
	ms, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || ms <= 0 {
		return 0
	}
	age := time.Since(time.UnixMilli(ms)).Seconds()
	if age < 0 {
		return 0
	}
	return age
}

func isNoSuchKeyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such key")
}

func isNoGroupErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "nogroup")
}
