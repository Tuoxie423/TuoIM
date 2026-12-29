package config

import (
	"log"

	"github.com/go-redis/redis/v8"
	"github.com/spf13/viper"
	"gorm.io/gorm"
)

var Global AppConfig

type MySQL struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	Name     string `mapstructure:"name"`
	MaxCon   int    `mapstructure:"max_con"`
}

type Redis struct {
	Addr        string `mapstructure:"addr"`
	Password    string `mapstructure:"password"`
	DB          int    `mapstructure:"db"`
	PoolSize    int    `mapstructure:"poolSize"`
	MinIdleConn int    `mapstructure:"minIdleConn"`
}

type Timeout struct {
	// 心跳超时和在线状态的有效期都用这个值，单位是秒。
	HeartbeatTimeout int `mapstructure:"heartbeatTimeout"`
}

type Snowflake struct {
	Node int64 `mapstructure:"node"` // 同时跑多个实例时，节点号不能重复。
}

type Port struct {
	Server    string `mapstructure:"server"`
	WebSocket string `mapstructure:"webSocket"`
}

type Log struct {
	Output     string `mapstructure:"output"`
	File       string `mapstructure:"file"`
	FormatJson bool   `mapstructure:"format_json"`
}

type Jwt struct {
	AccessTokenSecret string `mapstructure:"accessSecret"`
	AccessExpireTime  int    `mapstructure:"accessExpire"`
}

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

	if Global.Jwt.AccessTokenSecret == "" {
		log.Fatal("config: jwt.accessSecret 不能为空")
	}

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
