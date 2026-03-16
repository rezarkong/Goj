package repo

import (
	"context"
	"time"

	"gin_gorm_oj/internal/domain/models"
)

func ClaimOutboxForPublish(ctx context.Context, eventID uint, now time.Time, claimUntil time.Time) (bool, error) {
	tx := models.DB.WithContext(ctx).
		Model(&models.OutboxEvent{}).
		Where("id = ? AND status = ? AND next_retry_at <= ?", eventID, models.OutboxStatusPending, now).
		Updates(map[string]interface{}{
			"status":        models.OutboxStatusPublishing,
			"next_retry_at": claimUntil,
		})
	if tx.Error != nil {
		return false, tx.Error
	}
	return tx.RowsAffected > 0, nil
}

func MarkOutboxPublished(ctx context.Context, eventID uint, now time.Time) error {
	return models.DB.WithContext(ctx).
		Model(&models.OutboxEvent{}).
		Where("id = ?", eventID).
		Updates(map[string]interface{}{
			"status":        models.OutboxStatusPublished,
			"next_retry_at": now,
		}).Error
}

func MarkOutboxRetryPending(ctx context.Context, eventID uint, retryCount int, nextRetryAt time.Time) error {
	return models.DB.WithContext(ctx).
		Model(&models.OutboxEvent{}).
		Where("id = ?", eventID).
		Updates(map[string]interface{}{
			"status":        models.OutboxStatusPending,
			"retry_count":   retryCount,
			"next_retry_at": nextRetryAt,
		}).Error
}

func MarkOutboxFailed(ctx context.Context, eventID uint) error {
	return models.DB.WithContext(ctx).
		Model(&models.OutboxEvent{}).
		Where("id = ?", eventID).
		Update("status", models.OutboxStatusFailed).Error
}
