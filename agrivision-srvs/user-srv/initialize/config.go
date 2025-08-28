package initialize

import (
	"encoding/json"
	"fmt"

	"github.com/nacos-group/nacos-sdk-go/clients"
	"github.com/nacos-group/nacos-sdk-go/common/constant"
	"github.com/nacos-group/nacos-sdk-go/vo"
	"github.com/spf13/viper"
	"go.uber.org/zap"

	"agrivision-srvs/user-srv/global"
)

// viper读取配置文件

func GetEnvInfo(env string) bool {
	viper.AutomaticEnv()
	return viper.GetBool(env)
	//刚才设置的环境变量 想要生效 我们必须得重启goland
}

// 从nacos中读取全部配置，并将配置信息保存到全局变量中
func InitConfig() {
	// 读取环境变量，判断当前是否为debug模式
	debug := GetEnvInfo("AGRIVISION_DEBUG")
	configFilePrefix := "config"
	// 根据环境变量的不同，读取不同的配置文件
	configFileName := fmt.Sprintf("user-srv/%s-pro.yaml", configFilePrefix)
	if debug {
		configFileName = fmt.Sprintf("user-srv/%s-debug.yaml", configFilePrefix)
	}

	v := viper.New()
	// 设置配置文件的路径
	v.SetConfigFile(configFileName)
	// 读取配置文件
	if err := v.ReadInConfig(); err != nil {
		panic(err)
	}
	// 将配置文件中的内容读取到全局变量global.NacosConfig中
	if err := v.Unmarshal(&global.NacosConfig); err != nil {
		panic(err)
	}
	zap.S().Infof("nacos配置信息: %v", global.NacosConfig)

	// Nacos服务器配置（IP 和端口）
	sc := []constant.ServerConfig{
		{
			IpAddr: global.NacosConfig.Host,
			Port:   global.NacosConfig.Port,
		},
	}

	// Nacos客户端配置（命名空间、超时时间、日志目录等）
	cc := constant.ClientConfig{
		NamespaceId:         global.NacosConfig.Namespace,
		TimeoutMs:           5000,
		NotLoadCacheAtStart: true,
		LogDir:              "tmp/nacos/log",
		CacheDir:            "tmp/nacos/cache",
		RotateTime:          "1h",
		MaxAge:              3,
		LogLevel:            "debug",
	}

	configClient, err := clients.CreateConfigClient(map[string]interface{}{
		"serverConfigs": sc, // Nacos服务器地址列表
		"clientConfig":  cc, // 客户端行为配置（超时、日志目录等）
	})
	if err != nil {
		panic(err)
	}

	// 从 Nacos 服务器拉取指定配置内容
	/*客户端向 Nacos 服务器发送 HTTP 请求获取配置。
	Nacos 根据 DataId + Group 定位具体配置内容*/
	content, err := configClient.GetConfig(
		vo.ConfigParam{
			DataId: global.NacosConfig.DataId, // 配置的唯一标识
			Group:  global.NacosConfig.Group,  // 配置分组
		},
	)
	if err != nil {
		panic(err)
	}

	// 将配置内容content解析到全局变量global.ServerConfig中
	err = json.Unmarshal([]byte(content), &global.ServerConfig)
	if err != nil {
		zap.S().Fatalf("读取nacos配置失败： %s", err.Error())
	}
}
