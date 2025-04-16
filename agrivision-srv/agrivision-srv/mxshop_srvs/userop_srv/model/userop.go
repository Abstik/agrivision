package model

const (
	LEAVING_MESSAGES = iota + 1
	COMPLAINT
	INQUIRY
	POST_SALE
	WANT_TO_BUY
)

// 留言信息结构体
type LeavingMessages struct {
	BaseModel
	User        int32  `gorm:"type:int;index"` // 用户id
	MessageType int32  `gorm:"type:int comment '留言类型: 1(留言),2(投诉),3(询问),4(售后),5(求购)'"`
	Subject     string `gorm:"type:varchar(100)"` // 主题
	Message     string // 留言内容（默认为text类型）
	File        string `gorm:"type:varchar(200)"` // oss服务，文件路径
}

// 地址结构体
type Address struct {
	BaseModel
	User         int32  `gorm:"type:int;index"`    // 用户id
	Province     string `gorm:"type:varchar(10)"`  // 省份
	City         string `gorm:"type:varchar(10)"`  // 城市
	District     string `gorm:"type:varchar(20)"`  // 区
	Address      string `gorm:"type:varchar(100)"` // 详细地址
	SignerName   string `gorm:"type:varchar(20)"`  // 收件人姓名
	SignerMobile string `gorm:"type:varchar(11)"`  // 收件人手机
}

// 用户收藏结构体
type UserFav struct {
	BaseModel
	User  int32 `gorm:"type:int;index:idx_user_goods,unique"` // 用户id（加联合唯一索引）
	Goods int32 `gorm:"type:int;index:idx_user_goods,unique"` // 商品id（加联合唯一索引）
}
