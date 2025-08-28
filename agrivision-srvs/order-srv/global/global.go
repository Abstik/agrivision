package global

import (
	"gorm.io/gorm"

	proto2 "agrivision-srvs/goods-srv/proto"
	"agrivision-srvs/order-srv/config"
	"agrivision-srvs/order-srv/proto"
)

// 全局变量
var (
	DB           *gorm.DB
	ServerConfig config.ServerConfig
	NacosConfig  config.NacosConfig // 通过nacos配置去nacos上获取全部配置ServerConfig

	GoodsSrvClient     proto2.GoodsClient    // 商品微服务的客户端连接
	InventorySrvClient proto.InventoryClient // 库存微服务的客户端连接
)
