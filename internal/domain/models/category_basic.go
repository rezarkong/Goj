package models

import (
	"time"

	"gorm.io/gorm"
)

type CategoryBasic struct {
	Id             []byte         `gorm:"column:id;type:BINARY(16);primaryKey;not null;default:(UUID_TO_BIN(UUID(), 1));" json:"id"`
	Identity       string         `gorm:"column:identity;type:varchar(36);not null;unique;" json:"identity"`
	ParentIdentity string         `gorm:"column:parent_identity;type:varchar(36);" json:"parent_identity"`
	Name           string         `gorm:"column:name;type:varchar(32);not null;index:idx_category_name;" json:"name"`
	CreatedAt      time.Time      `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;" json:"created_at"`
	UpdatedAt      time.Time      `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;" json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index:idx_category_deleted" json:"deleted_at"`
}

func (CategoryBasic) TableName() string {
	return "category_basic"
}
