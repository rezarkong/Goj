package models

import (
	"time"

	"gorm.io/gorm"
)

type ProblemCategory struct {
	//gorm.Model
	Id            []byte         `gorm:"column:id;type:binary(16);primaryKey;not null;default:(UUID_TO_BIN(UUID(), 1));" json:"id"`
	CreatedAt     time.Time      `gorm:"column:created_at;type:DATETIME;not null;default:CURRENT_TIMESTAMP;" json:"created_at"`
	UpdatedAt     time.Time      `gorm:"column:updated_at;type:DATETIME;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;" json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"column:deleted_at;type:DATETIME;index:idx_problem_category_deleted" json:"deleted_at"`
	ProblemId     string         `gorm:"column:problem_id;type:VARCHAR(36);not null;" json:"problem_id"`
	CategoryId    string         `gorm:"column:category_id;type:VARCHAR(36);not null;" json:"category_id"`
	CategoryBasic *CategoryBasic `gorm:"foreignKey:CategoryId;references:Identity;" json:"category_basic"`
}

func (ProblemCategory) TableName() string {
	return "problem_category"
}
