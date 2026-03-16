package metrics

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	HTTPRequestTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "http_requests_total", Help: "Total HTTP requests"},
		[]string{"method", "path", "status"},
	)
	HTTPRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request latency in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
	JudgeTaskTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "judge_task_total", Help: "Judge task events"},
		[]string{"result"},
	)
	JudgeE2EDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "judge_end_to_end_duration_seconds",
			Help:    "End-to-end duration from submit creation to judge completion",
			Buckets: prometheus.DefBuckets,
		},
	)
	OutboxPublishDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "outbox_publish_duration_seconds",
			Help:    "Outbox publish latency",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"result"},
	)
	OutboxPublishTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "outbox_publish_total", Help: "Outbox publish attempts"},
		[]string{"result"},
	)
	QueueReclaimTotal = prometheus.NewCounter(
		prometheus.CounterOpts{Name: "judge_queue_reclaim_total", Help: "Total reclaimed messages"},
	)
	RateLimitDecisionTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "rate_limit_decision_total", Help: "Rate limit decisions"},
		[]string{"scope", "mode", "result"},
	)
	JudgeQueueBacklogAgeSeconds = prometheus.NewGauge(
		prometheus.GaugeOpts{Name: "judge_queue_backlog_age_seconds", Help: "Age of oldest pending queue message"},
	)
	JudgeDLQEnqueueTotal = prometheus.NewCounter(
		prometheus.CounterOpts{Name: "judge_dlq_enqueue_total", Help: "Total DLQ enqueue events"},
	)
)

func init() {
	prometheus.MustRegister(
		HTTPRequestTotal,
		HTTPRequestDuration,
		JudgeTaskTotal,
		JudgeE2EDuration,
		OutboxPublishDuration,
		OutboxPublishTotal,
		QueueReclaimTotal,
		RateLimitDecisionTotal,
		JudgeQueueBacklogAgeSeconds,
		JudgeDLQEnqueueTotal,
	)
}

func Gin() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}
		status := strconv.Itoa(c.Writer.Status())
		HTTPRequestTotal.WithLabelValues(c.Request.Method, path, status).Inc()
		HTTPRequestDuration.WithLabelValues(c.Request.Method, path).Observe(time.Since(start).Seconds())
	}
}

func Handler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}
