package initial

import (
	"log"

	"ginchat/config"
	"ginchat/utils"
)

func InitSnowflake() {
	if err := utils.InitIDGenerator(config.Global.Snowflake.Node); err != nil {
		log.Fatal("Failed to init snowflake:", err)
	}
}
