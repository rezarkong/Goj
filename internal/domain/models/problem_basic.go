package models

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

type ProblemBasic struct {
	Id                []byte             `gorm:"column:id;type:BINARY(16);primaryKey;not null;default:(UUID_TO_BIN(UUID(), 1));" json:"id"`
	CreatedAt         time.Time          `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;" json:"created_at"`
	UpdatedAt         time.Time          `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;" json:"updated_at"`
	DeletedAt         gorm.DeletedAt     `gorm:"index:idx_problem_deleted" json:"deleted_at"`
	Identity          string             `gorm:"column:identity;type:varchar(36);not null;uniqueIndex:idx_problem_identity;" json:"identity"`
	ProblemCategories []*ProblemCategory `gorm:"foreignKey:ProblemId;references:Identity;"`
	Title             string             `gorm:"column:title;type:varchar(256);not null;index:idx_problem_title;" json:"title"`
	Author            string             `gorm:"column:author;type:varchar(256);not null;default:admin;" json:"author"`
	Content           string             `gorm:"column:content;type:text;not null;" json:"content"`
	TryNumber         int                `gorm:"column:try_num;type:int;not null;default:0;" json:"try_num"`
	PassNumber        int                `gorm:"column:pass_num;type:int;not null;default:0;" json:"pass_num"`
	MaxRuntime        int                `gorm:"column:max_runtime;type:int;not null;default:1000;" json:"max_runtime"`
	MaxMemory         int                `gorm:"column:max_memory;type:int;not null;default:65536;" json:"max_memory"`
	TestCases         []*TestCase        `gorm:"foreignKey:ProblemIdentity;references:Identity;" json:"test_cases"`
}

func (table *ProblemBasic) TableName() string {
	return "problem_basic"
}

func GetProblemList(keyword, categoryIdentity string) *gorm.DB {
	tx := DB.Model(new(ProblemBasic)).Preload("ProblemCategories").Preload("ProblemCategories.CategoryBasic")
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		tx = tx.Where("title LIKE ? OR content LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if len(categoryIdentity) > 0 {
		tx = tx.Joins("JOIN problem_category pc ON pc.problem_id = problem_basic.identity").Where("pc.category_id = ?", categoryIdentity).Distinct("problem_basic.identity")
	}
	return tx.Order("problem_basic.created_at DESC")
}
