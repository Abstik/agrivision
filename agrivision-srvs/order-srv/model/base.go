package model

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

// 自定义gorm类型，一个字符串切片
type GormList []string

func (g GormList) Value() (driver.Value, error) {
	return json.Marshal(g)
}

// 实现 sql.Scanner 接口，Scan 将 value 扫描至 Jsonb
func (g *GormList) Scan(value interface{}) error {
	return json.Unmarshal(value.([]byte), &g)
}

// 定义基础模型（重写gorm.Model{}）
type BaseModel struct {
	ID        int32          `gorm:"primarykey;type:int" json:"id"`
	CreatedAt time.Time      `gorm:"column:add_time;autoCreateTime" json:"-"`
	UpdatedAt time.Time      `gorm:"column:update_time;autoUpdateTime" json:"-"`
	DeletedAt gorm.DeletedAt `json:"-"`
}
