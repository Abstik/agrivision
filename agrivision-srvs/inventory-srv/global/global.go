package global

import (
	"gorm.io/gorm"

	"agrivision-srvs/inventory-srv/config"
)

var (
	DB           *gorm.DB
	ServerConfig config.ServerConfig
	NacosConfig  config.NacosConfig
)
