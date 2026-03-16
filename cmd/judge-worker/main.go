package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/platform/config"
	"gin_gorm_oj/internal/platform/logger"
	"gin_gorm_oj/internal/platform/metrics"
	"gin_gorm_oj/internal/queue/judge/core"
	"gin_gorm_oj/internal/queue/judge/queue"
	judgeworker "gin_gorm_oj/internal/queue/judge/worker"

	"github.com/redis/go-redis/v9"
)

var disableAutoClaim int32
var problemCache *judgeworker.ProblemCache

func main() {
	if err := config.LoadDotEnvIfExists(); err != nil {
		logger.L.Error("load .env failed", "error", err)
		log.Fatalf("load .env failed: %v", err)
	}
	logger.ConfigureFromEnv()
	if err := config.Validate(); err != nil {
		logger.L.Error("config validation failed", "error", err)
		log.Fatalf("config validation failed: %v", err)
	}
	if err := models.InitFromEnv(); err != nil {
		logger.L.Error("init dependencies failed", "error", err)
		log.Fatalf("init dependencies failed: %v", err)
	}
	defer func() {
		if err := models.Close(); err != nil {
			logger.L.Error("close dependencies failed", "error", err)
		}
	}()

	cacheTTL := time.Duration(config.GetInt("JUDGE_PROBLEM_CACHE_TTL_SEC", 30)) * time.Second
	cacheMax := config.GetInt("JUDGE_PROBLEM_CACHE_MAX", 1000)
	problemCache = judgeworker.NewProblemCache(cacheTTL, cacheMax)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := judgequeue.EnsureGroup(ctx); err != nil {
		logger.L.Error("ensure stream group failed", "error", err)
		log.Fatalf("ensure stream group failed: %v", err)
	}

	workers := config.GetInt("JUDGE_WORKERS", 2)
	if workers < 1 {
		workers = 1
	}
	host, _ := os.Hostname()
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		consumer := host + "-worker-" + strconv.Itoa(i+1)
		go func(name string) {
			defer wg.Done()
			runConsumer(ctx, name)
		}(consumer)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	logger.L.Info("judge-worker shutdown signal received")
	cancel()
	wg.Wait()
	logger.L.Info("judge-worker stopped")
}

func runConsumer(ctx context.Context, consumer string) {
	stream := judgequeue.StreamName()
	group := judgequeue.GroupName()
	readCount := int64(config.GetInt("JUDGE_READ_COUNT", 16))
	if readCount < 1 {
		readCount = 1
	}
	concurrency := config.GetInt("JUDGE_CONSUMER_CONCURRENCY", 4)
	if concurrency < 1 {
		concurrency = 1
	}
	reclaimInterval := time.Duration(config.GetInt("JUDGE_RECLAIM_INTERVAL_SEC", 10)) * time.Second
	if reclaimInterval <= 0 {
		reclaimInterval = 10 * time.Second
	}
	ticker := time.NewTicker(reclaimInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}
		streams, err := models.RDB.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: consumer,
			Streams:  []string{stream, ">"},
			Count:    readCount,
			Block:    3 * time.Second,
		}).Result()
		if err != nil {
			if err != redis.Nil && ctx.Err() == nil {
				logger.L.Error("xreadgroup failed", "consumer", consumer, "error", err)
			}
		} else {
			msgs := make([]redis.XMessage, 0, int(readCount))
			for _, s := range streams {
				msgs = append(msgs, s.Messages...)
			}
			processMessagesConcurrently(ctx, stream, group, consumer, msgs, concurrency)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			reclaimStale(ctx, stream, group, consumer)
		default:
		}
	}
}

func processMessagesConcurrently(ctx context.Context, stream, group, consumer string, msgs []redis.XMessage, concurrency int) {
	if len(msgs) == 0 {
		return
	}
	processInParallel(msgs, concurrency, func(m redis.XMessage) {
		if ctx.Err() != nil {
			return
		}
		processMessage(ctx, stream, group, consumer, m)
	})
}

func reclaimStale(ctx context.Context, stream, group, consumer string) {
	minIdle := time.Duration(config.GetInt("JUDGE_RECLAIM_MIN_IDLE_SEC", 30)) * time.Second
	if minIdle <= 0 {
		minIdle = 30 * time.Second
	}
	if atomic.LoadInt32(&disableAutoClaim) == 1 {
		reclaimStaleWithXClaim(ctx, stream, group, consumer, minIdle)
		return
	}
	msgs, _, err := models.RDB.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream:   stream,
		Group:    group,
		MinIdle:  minIdle,
		Start:    "0-0",
		Count:    20,
		Consumer: consumer,
	}).Result()
	if err != nil && err != redis.Nil {
		if isUnknownCommandErr(err) {
			atomic.StoreInt32(&disableAutoClaim, 1)
			logger.L.Warn("xautoclaim unsupported by redis, fallback to xclaim", "error", err)
			reclaimStaleWithXClaim(ctx, stream, group, consumer, minIdle)
			return
		}
		logger.L.Error("xautoclaim failed", "consumer", consumer, "error", err)
		return
	}
	if len(msgs) > 0 {
		metrics.QueueReclaimTotal.Add(float64(len(msgs)))
	}
	for _, msg := range msgs {
		processMessage(ctx, stream, group, consumer, msg)
	}
}

func reclaimStaleWithXClaim(ctx context.Context, stream, group, consumer string, minIdle time.Duration) {
	pending, err := models.RDB.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: stream,
		Group:  group,
		Start:  "-",
		End:    "+",
		Count:  20,
	}).Result()
	if err != nil && err != redis.Nil {
		logger.L.Error("xpending failed", "consumer", consumer, "error", err)
		return
	}
	if len(pending) == 0 {
		return
	}
	ids := make([]string, 0, len(pending))
	for _, p := range pending {
		if p.Idle >= minIdle {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	msgs, err := models.RDB.XClaim(ctx, &redis.XClaimArgs{
		Stream:   stream,
		Group:    group,
		Consumer: consumer,
		MinIdle:  minIdle,
		Messages: ids,
	}).Result()
	if err != nil && err != redis.Nil {
		logger.L.Error("xclaim failed", "consumer", consumer, "error", err)
		return
	}
	if len(msgs) > 0 {
		metrics.QueueReclaimTotal.Add(float64(len(msgs)))
	}
	for _, msg := range msgs {
		processMessage(ctx, stream, group, consumer, msg)
	}
}

func processMessage(ctx context.Context, stream, group, consumer string, msg redis.XMessage) {
	task := parseTask(msg)
	if task.SubmitID == "" || task.ProblemID == "" || (task.CodeBase64 == "" && strings.TrimSpace(task.CodePath) == "") {
		ackAndDelete(ctx, stream, group, msg.ID)
		return
	}

	claimed, err := judgeworker.ClaimSubmitForRun(ctx, models.DB, task.SubmitID, define.SubmitStatusPending, define.SubmitStatusRunning)
	if err != nil {
		logger.L.Error("claim running status failed", "submit_id", task.SubmitID, "error", err)
		return
	}
	if !claimed {
		metrics.JudgeTaskTotal.WithLabelValues("duplicate_skip").Inc()
		ackAndDelete(ctx, stream, group, msg.ID)
		return
	}

	code, err := loadSubmitCode(task)
	if err != nil {
		handleRetryOrDLQ(ctx, stream, group, msg.ID, task, "load code failed")
		return
	}

	problem, err := loadProblemWithCache(ctx, task.ProblemID)
	if err != nil {
		handleRetryOrDLQ(ctx, stream, group, msg.ID, task, "query problem failed")
		return
	}
	if len(problem.TestCases) == 0 {
		updateSubmit(task.SubmitID, define.SubmitStatusInternalErr, "", 0, 0)
		metrics.JudgeTaskTotal.WithLabelValues("internal_error").Inc()
		sendDLQ(ctx, task, "problem has no test cases")
		ackAndDelete(ctx, stream, group, msg.ID)
		return
	}

	status, srcPath, timeMs, memoryKB, judgeErr := judgecore.Judge(task.SubmitID, task.CodeType, code, problem)
	if judgeErr != nil {
		handleRetryOrDLQ(ctx, stream, group, msg.ID, task, judgeErr.Error())
		return
	}
	metrics.JudgeTaskTotal.WithLabelValues(statusLabel(status)).Inc()
	updateSubmit(task.SubmitID, status, srcPath, timeMs, memoryKB)
	ackAndDelete(ctx, stream, group, msg.ID)
}

func loadProblemWithCache(ctx context.Context, problemID string) (*models.ProblemBasic, error) {
	if problemCache != nil {
		if p, ok := problemCache.Get(problemID); ok {
			return p, nil
		}
	}
	problem := &models.ProblemBasic{}
	if err := models.DB.WithContext(ctx).Where("identity = ?", problemID).Preload("TestCases").First(problem).Error; err != nil {
		return nil, err
	}
	if problemCache != nil {
		problemCache.Set(problemID, problem)
	}
	return problem, nil
}

func handleRetryOrDLQ(ctx context.Context, stream, group, msgID string, task judgequeue.SubmitTask, reason string) {
	maxRetry := config.GetInt("JUDGE_MAX_RETRY", 3)
	if task.Attempt < maxRetry {
		task.Attempt++
		if err := models.DB.Model(&models.SubmitBasic{}).Where("identity = ?", task.SubmitID).Update("status", define.SubmitStatusPending).Error; err != nil {
			logger.L.Error("reset submit pending failed", "submit_id", task.SubmitID, "error", err)
			return
		}
		if err := judgequeue.Enqueue(ctx, task); err != nil {
			logger.L.Error("requeue failed", "submit_id", task.SubmitID, "error", err)
			return
		}
		metrics.JudgeTaskTotal.WithLabelValues("retry").Inc()
		ackAndDelete(ctx, stream, group, msgID)
		return
	}
	updateSubmit(task.SubmitID, define.SubmitStatusInternalErr, "", 0, 0)
	metrics.JudgeTaskTotal.WithLabelValues("dlq").Inc()
	sendDLQ(ctx, task, reason)
	ackAndDelete(ctx, stream, group, msgID)
}

func sendDLQ(ctx context.Context, task judgequeue.SubmitTask, reason string) {
	if err := judgequeue.EnqueueDLQ(ctx, task, reason); err != nil {
		logger.L.Error("enqueue dlq failed", "submit_id", task.SubmitID, "error", err)
		return
	}
	metrics.JudgeDLQEnqueueTotal.Inc()
}

func parseTask(msg redis.XMessage) judgequeue.SubmitTask {
	attempt := toInt(msg.Values["attempt"], 1)
	if attempt < 1 {
		attempt = 1
	}
	return judgequeue.SubmitTask{
		SubmitID:     toString(msg.Values["submit_id"]),
		ProblemID:    toString(msg.Values["problem_id"]),
		UserIdentity: toString(msg.Values["user_identity"]),
		CodeType:     toInt(msg.Values["type"], define.CodeTypeGo),
		CodeBase64:   toString(msg.Values["code"]),
		CodePath:     toString(msg.Values["code_path"]),
		Attempt:      attempt,
	}
}

func loadSubmitCode(task judgequeue.SubmitTask) ([]byte, error) {
	if strings.TrimSpace(task.CodePath) != "" {
		if b, err := os.ReadFile(task.CodePath); err == nil && len(b) > 0 {
			return b, nil
		}
	}
	return judgequeue.DecodeCode(task.CodeBase64)
}

func updateSubmit(submitID string, status int, srcPath string, timeMs int, memoryKB int) {
	submit := models.SubmitBasic{}
	if err := models.DB.Select("created_at").Where("identity = ?", submitID).First(&submit).Error; err == nil && !submit.CreatedAt.IsZero() {
		metrics.JudgeE2EDuration.Observe(time.Since(submit.CreatedAt).Seconds())
	}

	updates := map[string]interface{}{"status": status}
	if strings.TrimSpace(srcPath) != "" {
		updates["path"] = srcPath
	}
	updates["time"] = timeMs
	updates["memory"] = memoryKB
	if err := models.DB.Model(&models.SubmitBasic{}).Where("identity = ?", submitID).Updates(updates).Error; err != nil {
		logger.L.Error("update submit failed", "submit_id", submitID, "error", err)
	}
}

func ackAndDelete(ctx context.Context, stream, group, msgID string) {
	pipe := models.RDB.TxPipeline()
	pipe.XAck(ctx, stream, group, msgID)
	pipe.XDel(ctx, stream, msgID)
	if _, err := pipe.Exec(ctx); err != nil {
		logger.L.Error("xack+xdel pipeline failed", "message_id", msgID, "error", err)
	}
}

func statusLabel(status int) string {
	switch status {
	case define.SubmitStatusAccepted:
		return "accepted"
	case define.SubmitStatusWrongAnswer:
		return "wrong_answer"
	case define.SubmitStatusTimeLimit:
		return "time_limit"
	case define.SubmitStatusMemoryLimit:
		return "memory_limit"
	case define.SubmitStatusRuntimeError:
		return "runtime_error"
	case define.SubmitStatusCompileError:
		return "compile_error"
	default:
		return "internal_error"
	}
}

func toString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case []byte:
		return strings.TrimSpace(string(t))
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func toInt(v interface{}, fallback int) int {
	s := toString(v)
	if s == "" {
		return fallback
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

func isUnknownCommandErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(strings.ToLower(err.Error()), "unknown command")
}
