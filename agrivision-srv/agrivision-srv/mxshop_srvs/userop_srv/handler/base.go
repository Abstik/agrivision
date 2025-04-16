package handler

import (
	"gorm.io/gorm"

	"mxshop_srvs/userop_srv/proto"
)

// 将三个protobuf的服务都继承自UserOpServer，这样只使用UserOpServer就可以调用三个服务的相关方法
type UserOpServer struct {
	proto.UnimplementedAddressServer
	proto.UnimplementedUserFavServer
	proto.UnimplementedMessageServer
}

// 分页查询函数
func Paginate(page, pageSize int) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if page == 0 {
			page = 1
		}

		switch {
		case pageSize > 100:
			pageSize = 100
		case pageSize <= 0:
			pageSize = 10
		}

		offset := (page - 1) * pageSize
		return db.Offset(offset).Limit(pageSize)
	}
}
