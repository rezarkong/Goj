package worker

import (
	"context"

	"gorm.io/gorm"
)

func ClaimSubmitForRun(ctx context.Context, db *gorm.DB, submitID string, pendingStatus, runningStatus int) (bool, error) {
	tx := db.WithContext(ctx).
		Table("submit_basic").
		Where("identity = ? AND status = ?", submitID, pendingStatus).
		Update("status", runningStatus)
	if tx.Error != nil {
		return false, tx.Error
	}
	return tx.RowsAffected > 0, nil
}
