package initial

import (
	"context"
	"ginchat/config"
	"log"

	"github.com/go-redis/redis/v8"
)

func InitRedis() {
	config.Global.Red = redis.NewClient(&redis.Options{
		Addr:         config.Global.Redis.Addr,
		Password:     config.Global.Redis.Password,
		DB:           config.Global.Redis.DB,
		PoolSize:     config.Global.Redis.PoolSize,
		MinIdleConns: config.Global.Redis.MinIdleConn,
	})
	if _, err := config.Global.Red.Ping(context.Background()).Result(); err != nil {
		log.Fatal("Failed to connect Redis:", err)
	}
}
