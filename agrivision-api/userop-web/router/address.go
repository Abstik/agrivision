package router

import (
	"github.com/gin-gonic/gin"

	"agrivision-api/userop-web/api/address"
	"agrivision-api/userop-web/middlewares"
)

func InitAddressRouter(Router *gin.RouterGroup) {
	AddressRouter := Router.Group("address").Use(middlewares.JWTAuth())
	{
		AddressRouter.GET("", address.List)
		AddressRouter.POST("", address.New)
		AddressRouter.DELETE("/:id", address.Delete)
		AddressRouter.PUT("/:id", address.Update)
	}
}
