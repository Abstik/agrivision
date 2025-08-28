package model

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

// 购物车结构体（一个结构体只保存购物车中一种商品信息）
type ShoppingCart struct {
	BaseModel
	User    int32 `gorm:"type:int;index"` // 用户id，在购物车列表中我们需要查询当前用户的购物车记录
	Goods   int32 `gorm:"type:int;index"` // 商品id，加索引：我们需要查询时候， 1. 会影响插入性能 2. 会占用磁盘
	Nums    int32 `gorm:"type:int"`       // 商品数量
	Checked bool  // 是否被选中
}

// 订单结构体（不冗余商品信息）
type OrderInfo struct {
	BaseModel

	User    int32  `gorm:"type:int;index"`                                     // 用户id
	OrderSn string `gorm:"type:varchar(30);index"`                             //订单号，我们平台自己生成的唯一订单号（加索引方便查询）
	PayType string `gorm:"type:varchar(20) comment 'alipay(支付宝)， wechat(微信)'"` //支付方式

	Status     string     `gorm:"type:varchar(20)  comment 'PAYING(待支付), TRADE_SUCCESS(成功)， TRADE_CLOSED(超时关闭), WAIT_BUYER_PAY(交易创建), TRADE_FINISHED(交易结束)'"`
	TradeNo    string     `gorm:"type:varchar(100) comment '交易号'"` // 交易号就是支付宝的订单号 为了方便查账
	OrderMount float32    // 订单总金额
	PayTime    *time.Time `gorm:"type:datetime"` // 支付时间

	Address      string `gorm:"type:varchar(100)"` // 收货地址
	SignerName   string `gorm:"type:varchar(20)"`  // 收货人
	SingerMobile string `gorm:"type:varchar(11)"`  // 收货人手机
	Post         string `gorm:"type:varchar(20)"`  // 邮编
}

// 订单结构体（冗余商品信息字段）（一个结构体只存一个订单中的一个商品信息）
type OrderGoods struct {
	BaseModel

	Order int32 `gorm:"type:int;index"` // 订单id
	Goods int32 `gorm:"type:int;index"` // 商品id

	//把商品的信息保存下来了，字段冗余，1.为了减少跨服务查询 2.记录提交订单时的商品信息，因为商品信息之后可能更改
	GoodsName  string `gorm:"type:varchar(100);index"`
	GoodsImage string `gorm:"type:varchar(200)"`
	GoodsPrice float32
	Nums       int32 `gorm:"type:int"`
}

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

// 库存扣减历史结构体
type StockSellDetail struct {
	OrderSn string          `gorm:"type:varchar(200);index:idx_order_sn,unique;"` // 订单号
	Status  int32           `gorm:"type:varchar(200)"`                            // 1表示已扣减 2表示已归还
	Detail  GoodsDetailList `gorm:"type:varchar(200)"`                            // 扣减的商品信息（商品id:数量），便于归还库存
}
