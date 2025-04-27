package global

import (
	"gorm.io/gorm"

	"mxshop_srvs/user_srv/config"
)

// 初始化全局变量
var (
	DB           *gorm.DB
	ServerConfig config.ServerConfig
	NacosConfig  config.NacosConfig
)
