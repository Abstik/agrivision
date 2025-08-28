package global

import (
	"gorm.io/gorm"

	"agrivision-srvs/user-srv/config"
)

// 初始化全局变量
var (
	DB           *gorm.DB
	ServerConfig config.ServerConfig
	NacosConfig  config.NacosConfig
)
