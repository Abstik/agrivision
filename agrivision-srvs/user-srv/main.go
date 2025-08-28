package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/hashicorp/consul/api"
	uuid "github.com/satori/go.uuid"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"

	"agrivision-srvs/user-srv/global"
	"agrivision-srvs/user-srv/handler"
	"agrivision-srvs/user-srv/initialize"
	"agrivision-srvs/user-srv/proto"
	"agrivision-srvs/user-srv/utils"
)

func main() {
	IP := flag.String("ip", "0.0.0.0", "ip地址")
	Port := flag.Int("port", 50051, "端口号")

	// 初始化
	initialize.InitLogger()
	initialize.InitConfig()
	initialize.InitDB()
	zap.S().Info(global.ServerConfig)

	flag.Parse()
	zap.S().Info("ip: ", *IP)
	if *Port == 0 { // 如果端口为0，则随机获取一个可用的端口
		*Port, _ = utils.GetFreePort()
	}

	zap.S().Info("port: ", *Port)

	server := grpc.NewServer()
	proto.RegisterUserServer(server, &handler.UserServer{})
	lis, err := net.Listen("tcp", fmt.Sprintf("%s:%d", *IP, *Port))
	if err != nil {
		panic("failed to listen:" + err.Error())
	}
	// 注册服务健康检查
	grpc_health_v1.RegisterHealthServer(server, health.NewServer())

	// 将此用户服务注册到consul中
	cfg := api.DefaultConfig()
	cfg.Address = fmt.Sprintf("%s:%d", global.ServerConfig.ConsulInfo.Host,
		global.ServerConfig.ConsulInfo.Port)

	client, err := api.NewClient(cfg)
	if err != nil {
		panic(err)
	}
	// 生成对应的检查对象
	check := &api.AgentServiceCheck{
		// gRPC的Health Check机制来检测服务健康状态（consul会向此地址发送健康检查请求）（gRPC服务器必须注册grpc_health_v1.RegisterHealthServer）
		// Consul发送一个gRPC Check请求，调用healthpb.Health.Check方法。gRPC 服务器返回 SERVING（健康）或 NOT_SERVING（不健康）
		GRPC:                           fmt.Sprintf("192.168.26.1:%d", *Port),
		Timeout:                        "5s",  // 健康检查的超时时间
		Interval:                       "5s",  // 每5秒一次健康检查
		DeregisterCriticalServiceAfter: "15s", // 15秒内健康检查持续失败自动从注册中心删除该服务
	}

	// 生成注册对象
	registration := new(api.AgentServiceRegistration)
	registration.Name = global.ServerConfig.Name // consul中的此服务名称
	serviceID := fmt.Sprintf("%s", uuid.NewV4()) // 使用uuid生成一个随机唯一id，确保每个实例不同避免相互覆盖
	registration.ID = serviceID
	registration.Port = *Port // 设置端口
	registration.Tags = global.ServerConfig.Tags
	registration.Address = global.ServerConfig.Host // Consul 通过这个地址来检测 gRPC 服务是否存活
	registration.Check = check

	err = client.Agent().ServiceRegister(registration)
	if err != nil {
		panic(err)
	}

	go func() {
		err = server.Serve(lis)
		if err != nil {
			panic("failed to start grpc:" + err.Error())
		}
	}()

	//接收终止信号
	quit := make(chan os.Signal)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	if err = client.Agent().ServiceDeregister(serviceID); err != nil {
		zap.S().Info("注销失败")
	}
	zap.S().Info("注销成功")
}
