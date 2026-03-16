package models

import "time"

const (
	OutboxStatusPending    = 0
	OutboxStatusPublished  = 1
	OutboxStatusFailed     = 2
	OutboxStatusPublishing = 3
)

type OutboxEvent struct {
	ID          uint      `gorm:"primaryKey"`
	EventKey    string    `gorm:"column:event_key;type:varchar(64);uniqueIndex;not null"`
	Topic       string    `gorm:"column:topic;type:varchar(64);index;not null"`
	Payload     string    `gorm:"column:payload;type:longtext;not null"`
	Status      int       `gorm:"column:status;type:tinyint;index;default:0;not null"`
	RetryCount  int       `gorm:"column:retry_count;type:int;default:0;not null"`
	NextRetryAt time.Time `gorm:"column:next_retry_at;type:datetime;index;not null"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (OutboxEvent) TableName() string {
	return "outbox_event"
}
