package global

import (
	ut "github.com/go-playground/universal-translator"

	"agrivision-api/goods-web/config"
	"agrivision-api/goods-web/proto"
)

var (
	Trans ut.Translator

	ServerConfig = &config.ServerConfig{}

	NacosConfig = &config.NacosConfig{}

	GoodsSrvClient proto.GoodsClient

	InventorySrvClient proto.InventoryClient
)
