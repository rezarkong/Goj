package models

import (
	"time"

	"gorm.io/gorm"
)

type UserBasic struct {
	Id          []byte         `gorm:"column:id;type:BINARY(16);primaryKey;not null;default:(UUID_TO_BIN(UUID(), 1));" json:"id"`
	CreatedAt   time.Time      `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;" json:"created_at"`
	UpdatedAt   time.Time      `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;" json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index:idx_user_deleted" json:"deleted_at"`
	Identity    string         `gorm:"column:identity;type:varchar(32);unique;not null;" json:"identity"`
	Username    string         `gorm:"column:username;type:varchar(32);unique;not null;" json:"username"`
	Password    string         `gorm:"column:password;type:varchar(255);not null;" json:"password"`
	Nickname    string         `gorm:"column:nickname;type:varchar(255);not null;index:idx_user_nickname;" json:"nickname"`
	Phone       string         `gorm:"column:phone;type:varchar(16);" json:"phone"`
	Email       string         `gorm:"column:email;type:varchar(255);" json:"email"`
	Age         int            `gorm:"column:age;type:tinyint;" json:"age"`
	Gender      int            `gorm:"column:gender;type:tinyint;default:0;" json:"gender"`
	SubmitCount int            `gorm:"column:submit_count;type:int;default:0;" json:"submit_count"`
	PassCount   int            `gorm:"column:pass_count;type:int;default:0;" json:"pass_count"`
	Admin       int            `gorm:"column:admin;type:tinyint;default:0;" json:"admin"`
}

func (UserBasic) TableName() string {
	return "user_basic"
}
