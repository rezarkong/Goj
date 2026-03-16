package models

import (
	"time"

	"gorm.io/gorm"
)

type SubmitBasic struct {
	Id              []byte        `gorm:"column:id;type:binary(16);primaryKey;not null;default:(UUID_TO_BIN(UUID(), 1));" json:"id"`
	Identity        string        `gorm:"column:identity;type:varchar(36);unique;not null;" json:"identity"`
	ProblemIdentity string        `gorm:"column:problem_identity;type:varchar(36);not null;index:idx_submit_problem_time;index:idx_submit_user_problem_time;" json:"problem_identity"`
	UserIdentity    string        `gorm:"column:user_identity;type:varchar(36);not null;index:idx_submit_user_time;index:idx_submit_user_problem_time;" json:"user_identity"`
	Path            string        `gorm:"column:path;type:varchar(255);not null;" json:"path"`
	Type            int           `gorm:"column:type;type:tinyint;not null;default:0;" json:"type"`
	Status          int           `gorm:"column:status;type:tinyint;not null;default:0;index:idx_submit_status_time;" json:"status"`
	Time            int           `gorm:"column:time;type:int;not null;default:0;" json:"time"`
	Memory          int           `gorm:"column:memory;type:int;not null;default:0;" json:"memory"`
	CreatedAt       time.Time     `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;index:idx_submit_problem_time;index:idx_submit_user_time;index:idx_submit_user_problem_time;index:idx_submit_status_time" json:"created_at"`
	UserBasic       *UserBasic    `gorm:"foreignKey:UserIdentity;references:Identity;" json:"user_basic"`
	ProblemBasic    *ProblemBasic `gorm:"foreignKey:ProblemIdentity;references:Identity;" json:"problem_basic"`
}

func (SubmitBasic) TableName() string {
	return "submit_basic"
}

func GetSubmitList(ProblemIdentity, UserIdentity string, Status int) *gorm.DB {
	tx := DB.Model(&SubmitBasic{}).Preload("ProblemBasic", func(db *gorm.DB) *gorm.DB {
		return db.Omit("content")
	}).Preload("UserBasic", func(db *gorm.DB) *gorm.DB {
		return db.Omit("password")
	}).Order("created_at DESC")
	if ProblemIdentity != "" {
		tx = tx.Where("problem_identity = ?", ProblemIdentity)
	}
	if UserIdentity != "" {
		tx = tx.Where("user_identity = ?", UserIdentity)
	}
	if Status != 0 {
		tx = tx.Where("status = ?", Status)
	}
	return tx
}
