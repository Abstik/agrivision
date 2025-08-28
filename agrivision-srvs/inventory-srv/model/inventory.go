package model

import (
	"database/sql/driver"
	"encoding/json"
)

// 自定义gorm类型，实现 driver.Valuer 接口，根据定义的类型，转换成数据库类型
type GoodsDetail struct {
	Goods int32
	Num   int32
}

type GoodsDetailList []GoodsDetail

func (g GoodsDetailList) Value() (driver.Value, error) {
	return json.Marshal(g)
}

// 实现 sql.Scanner 接口，Scan 将 value 扫描至 Jsonb
func (g *GoodsDetailList) Scan(value interface{}) error {
	return json.Unmarshal(value.([]byte), &g)
}

// 商品库存信息
type Inventory struct {
	BaseModel
	Goods   int32 `gorm:"type:int;index"` // 商品id
	Stocks  int32 `gorm:"type:int"`       // 库存数量
	Version int32 `gorm:"type:int"`       // 分布式锁的乐观锁
}

// 新版商品库存信息
type InventoryNew struct {
	BaseModel
	Goods   int32 `gorm:"type:int;index"` // 商品id
	Stocks  int32 `gorm:"type:int"`       // 库存数量（不包含预扣减的库存）
	Version int32 `gorm:"type:int"`       // 分布式锁的乐观锁
	Freeze  int32 `gorm:"type:int"`       // 冻结库存的数量（用于下单时预扣减库存）
}

// 订单结构体
//type Delivery struct {
//	Goods   int32  `gorm:"type:int;index"`    // 商品id
//	Nums    int32  `gorm:"type:int"`          // 商品数量
//	OrderSn string `gorm:"type:varchar(200)"` // 订单号
//	Status  string `gorm:"type:varchar(200)"` // 状态：1. 表示等待支付 2. 表示支付成功 3. 失败
//}

// 库存扣减历史结构体
type StockSellDetail struct {
	OrderSn string          `gorm:"type:varchar(200);index:idx_order_sn,unique;"` // 订单号
	Status  int32           `gorm:"type:varchar(200)"`                            // 1表示已扣减 2表示已归还
	Detail  GoodsDetailList `gorm:"type:varchar(200)"`                            // 扣减的商品信息（商品id:数量），便于归还库存
}

//type InventoryHistory struct {
//	user int32
//	goods int32
//	nums int32
//	order int32
//	status int32 //1. 表示库存是预扣减， 幂等性， 2. 表示已经支付
//}
