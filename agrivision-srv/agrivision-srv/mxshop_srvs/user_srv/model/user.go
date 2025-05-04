package model

import (
	"time"

	"gorm.io/gorm"
)

// 定义基础模型（重写gorm.Model{}）
type BaseModel struct {
	ID        int32          `gorm:"primarykey;type:int" json:"id"`
	CreatedAt time.Time      `gorm:"column:add_time;autoCreateTime" json:"-"`
	UpdatedAt time.Time      `gorm:"column:update_time;autoUpdateTime" json:"-"`
	DeletedAt gorm.DeletedAt `json:"-"`
}

type User struct { // 数据库层面entity
	BaseModel
	Mobile   string     `gorm:"index:idx_mobile;unique;type:varchar(11);not null"`
	Password string     `gorm:"type:varchar(100);not null"`
	NickName string     `gorm:"type:varchar(20)"`
	Birthday *time.Time `gorm:"type:datetime"`
	Gender   string     `gorm:"column:gender;default:male;type:varchar(6) comment 'female表示女, male表示男'"`
	Role     int        `gorm:"column:role;default:1;type:int comment '1表示普通用户, 2表示管理员'"`
}
