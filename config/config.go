package config

import (
	"log"

	"github.com/go-redis/redis/v8"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

// Global 全局配置实例
var Global AppConfig

// MySQL 数据库配置
type MySQL struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	Name     string `mapstructure:"name"`
	MaxCon   int    `mapstructure:"max_con"` // 连接池最大连接数
}

// Redis 配置
type Redis struct {
	Addr        string `mapstructure:"addr"`
	Password    string `mapstructure:"password"`
	DB          int    `mapstructure:"db"`
	PoolSize    int    `mapstructure:"poolSize"`
	MinIdleConn int    `mapstructure:"minIdleConn"`
}

// Timeout 心跳/超时配置
type Timeout struct {
	// HeartbeatTimeout 心跳超时（秒）：超过这么久没收到客户端任何消息（含心跳）就判定掉线，
	// 同时也是 Redis 在线状态的 TTL（每收到一条消息续期一次）
	HeartbeatTimeout int `mapstructure:"heartbeatTimeout"`
}

// Snowflake 雪花 ID 配置
type Snowflake struct {
	Node int64 `mapstructure:"node"` // 节点号 0~1023，多实例部署时每个实例必须不同
}

// Port 端口配置
type Port struct {
	Server    string `mapstructure:"server"`
	WebSocket string `mapstructure:"webSocket"`
}

// Log 日志配置
type Log struct {
	Output     string `mapstructure:"output"`
	File       string `mapstructure:"file"`
	FormatJson bool   `mapstructure:"format_json"`
}

// Jwt JWT配置
type Jwt struct {
	AccessTokenSecret string `mapstructure:"accessSecret"`
	AccessExpireTime  int    `mapstructure:"accessExpire"`
}

// AppConfig 总配置
type AppConfig struct {
	MySQL     MySQL         `mapstructure:"mysql"`
	Redis     Redis         `mapstructure:"redis"`
	Timeout   Timeout       `mapstructure:"timeout"`
	Port      Port          `mapstructure:"port"`
	Log       Log           `mapstructure:"log"`
	DB        *gorm.DB      `mapstructure:"-"`
	Red       *redis.Client `mapstructure:"-"`
	Jwt       Jwt           `mapstructure:"jwt"`
	Snowflake Snowflake     `mapstructure:"snowflake"`
}

func LoadConfig() {
	viper.SetConfigName("config")
	viper.AddConfigPath(".")
	err := viper.ReadInConfig()
	if err != nil {
		log.Fatal("Faild to Read config:", err)
	}
	if err := viper.Unmarshal(&Global); err != nil {
		log.Fatalf("Failed to unmarshal config: %v", err)
	}

	// 必填项：JWT 密钥为空时任何人都能伪造 token
	if Global.Jwt.AccessTokenSecret == "" {
		log.Fatal("config: jwt.accessSecret 不能为空")
	}

	// 缺省值：端口为空时 http.Server 会监听 :80
	if Global.Port.Server == "" {
		Global.Port.Server = ":8080"
	}
	if Global.Port.WebSocket == "" {
		Global.Port.WebSocket = ":8081"
	}
	if Global.Timeout.HeartbeatTimeout <= 0 {
		Global.Timeout.HeartbeatTimeout = 60
	}
}
