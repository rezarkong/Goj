package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"gin_gorm_oj/internal/repo"
	"sync"
	"sync/atomic"
	"time"

	"gin_gorm_oj/internal/domain/models"
	"gin_gorm_oj/internal/platform/config"
	"gin_gorm_oj/internal/platform/logger"
	"gin_gorm_oj/internal/platform/metrics"
	"gin_gorm_oj/internal/queue/judge/queue"

	"gorm.io/gorm"
)

const SubmitTopic = "submit.judge"
const publishClaimTTL = 30 * time.Second

func CreateSubmitEvent(tx *gorm.DB, task judgequeue.SubmitTask) error {
	payload, err := json.Marshal(task)
	if err != nil {
		return err
	}
	event := models.OutboxEvent{
		EventKey:    task.SubmitID,
		Topic:       SubmitTopic,
		Payload:     string(payload),
		Status:      models.OutboxStatusPending,
		RetryCount:  0,
		NextRetryAt: time.Now(),
	}
	return tx.Create(&event).Error
}

func PublishPending(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	events := make([]models.OutboxEvent, 0, limit)
	if err := models.DB.Where("status = ? AND next_retry_at <= ?", models.OutboxStatusPending, time.Now()).
		Order("id ASC").
		Limit(limit).
		Find(&events).Error; err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return 0, nil
	}
	workers := config.GetInt("OUTBOX_PUBLISH_WORKERS", 4)
	published := publishEvents(ctx, events, workers, func(event models.OutboxEvent) (bool, error) {
		return publishOne(ctx, &event)
	})
	return published, nil
}

func publishEvents(ctx context.Context, events []models.OutboxEvent, workers int, publishFn func(models.OutboxEvent) (bool, error)) int {
	if len(events) == 0 {
		return 0
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(events) {
		workers = len(events)
	}
	var published int64
	jobs := make(chan models.OutboxEvent, len(events))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for event := range jobs {
				if ctx != nil && ctx.Err() != nil {
					return
				}
				ok, err := publishFn(event)
				if err != nil {
					logger.L.Error("publish outbox event failed", "event_id", event.ID, "event_key", event.EventKey, "error", err)
					continue
				}
				if ok {
					atomic.AddInt64(&published, 1)
				}
			}
		}()
	}
	for _, event := range events {
		jobs <- event
	}
	close(jobs)
	wg.Wait()
	return int(published)
}

func PublishByEventKey(ctx context.Context, eventKey string) error {
	event := models.OutboxEvent{}
	if err := models.DB.Where("event_key = ?", eventKey).First(&event).Error; err != nil {
		return err
	}
	_, err := publishOne(ctx, &event)
	return err
}

func publishOne(ctx context.Context, event *models.OutboxEvent) (bool, error) {
	start := time.Now()
	if event.Status != models.OutboxStatusPending {
		return false, nil
	}
	now := time.Now()
	claimUntil := now.Add(publishClaimTTL)
	claimed, err := repo.ClaimOutboxForPublish(ctx, event.ID, now, claimUntil)
	if err != nil {
		return false, err
	}
	if !claimed {
		return false, nil
	}
	if event.Topic != SubmitTopic {
		_ = repo.MarkOutboxFailed(ctx, event.ID)
		metrics.OutboxPublishTotal.WithLabelValues("failed").Inc()
		metrics.OutboxPublishDuration.WithLabelValues("failed").Observe(time.Since(start).Seconds())
		return false, errors.New("unsupported outbox topic")
	}
	task := judgequeue.SubmitTask{}
	if err := json.Unmarshal([]byte(event.Payload), &task); err != nil {
		_ = repo.MarkOutboxFailed(ctx, event.ID)
		metrics.OutboxPublishTotal.WithLabelValues("failed").Inc()
		metrics.OutboxPublishDuration.WithLabelValues("failed").Observe(time.Since(start).Seconds())
		return false, err
	}
	if err := judgequeue.Enqueue(ctx, task); err != nil {
		nextRetry := time.Now().Add(backoff(event.RetryCount + 1))
		_ = repo.MarkOutboxRetryPending(ctx, event.ID, event.RetryCount+1, nextRetry)
		metrics.OutboxPublishTotal.WithLabelValues("retry").Inc()
		metrics.OutboxPublishDuration.WithLabelValues("retry").Observe(time.Since(start).Seconds())
		return false, err
	}
	if err := repo.MarkOutboxPublished(ctx, event.ID, time.Now()); err != nil {
		return false, err
	}
	metrics.OutboxPublishTotal.WithLabelValues("published").Inc()
	metrics.OutboxPublishDuration.WithLabelValues("published").Observe(time.Since(start).Seconds())
	return true, nil
}

func backoff(retry int) time.Duration {
	if retry < 1 {
		retry = 1
	}
	if retry > 6 {
		retry = 6
	}
	return time.Duration(1<<uint(retry-1)) * time.Second
}

func CleanupOld(ctx context.Context, retention time.Duration, batch int) (int64, error) {
	if batch <= 0 {
		batch = 500
	}
	cutoff := time.Now().Add(-retention)
	tx := models.DB.WithContext(ctx).Where(
		"(status = ? OR status = ?) AND updated_at < ?",
		models.OutboxStatusPublished, models.OutboxStatusFailed, cutoff,
	).Limit(batch).Delete(&models.OutboxEvent{})
	return tx.RowsAffected, tx.Error
}
