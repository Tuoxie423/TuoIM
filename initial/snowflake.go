package initial

import (
	"log"

	"ginchat/config"
	"ginchat/utils"
)

// InitSnowflake 初始化雪花 ID 生成器（消息 ID 在入队前生成，不依赖数据库自增）
func InitSnowflake() {
	if err := utils.InitIDGenerator(config.Global.Snowflake.Node); err != nil {
		log.Fatal("Failed to init snowflake:", err)
	}
}
