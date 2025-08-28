package global

import (
	"gorm.io/gorm"

	proto2 "mxshop_srvs/goods_srv/proto"
	"mxshop_srvs/order_srv/config"
	"mxshop_srvs/order_srv/proto"
)

// 全局变量
var (
	DB           *gorm.DB
	ServerConfig config.ServerConfig
	NacosConfig  config.NacosConfig // 通过nacos配置去nacos上获取全部配置ServerConfig

	GoodsSrvClient     proto2.GoodsClient    // 商品微服务的客户端连接
	InventorySrvClient proto.InventoryClient // 库存微服务的客户端连接
)
