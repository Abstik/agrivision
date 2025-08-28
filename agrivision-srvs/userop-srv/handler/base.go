package handler

import (
	"agrivision-srvs/userop-srv/proto"
)

// 将三个protobuf的服务都继承自UserOpServer，这样只使用UserOpServer就可以调用三个服务的相关方法
type UserOpServer struct {
	proto.UnimplementedAddressServer
	proto.UnimplementedUserFavServer
	proto.UnimplementedMessageServer
}
