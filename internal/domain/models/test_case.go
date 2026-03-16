package models

import (
	"time"

	"gorm.io/gorm"
)

type TestCase struct {
	Id              []byte    `gorm:"column:id;type:binary(16);primaryKey;not null;unique;default:uuid_to_bin(UUID(), 1);" json:"id"`
	Identity        string    `gorm:"column:identity;type:varchar(36);not null;unique;" json:"identity"`
	ProblemIdentity string    `gorm:"column:problem_id;type:varchar(36);not null;" json:"problem_id"`
	Input           string    `gorm:"column:input;type:text;" json:"input"`
	Output          string    `gorm:"column:output;type:text;" json:"output"`
	CreatedAt       time.Time `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;" json:"updated_at"`
	gorm.DeletedAt
}
