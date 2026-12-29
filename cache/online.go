package cache

import (
	"context"
	"fmt"
	"time"

	"ginchat/config"
	"ginchat/logger"
)

const onlineKeyPrefix = "online:"

func onlineKey(userID int64) string {
	return fmt.Sprintf("%s%d", onlineKeyPrefix, userID)
}

func SetOnline(userID int64, ttl time.Duration) {
	if err := config.Global.Red.Set(context.Background(), onlineKey(userID), 1, ttl).Err(); err != nil {
		logger.Errorf("[cache] SetOnline 失败: userID=%d, err=%v", userID, err)
	}
}

func DelOnline(userID int64) {
	if err := config.Global.Red.Del(context.Background(), onlineKey(userID)).Err(); err != nil {
		logger.Errorf("[cache] DelOnline 失败: userID=%d, err=%v", userID, err)
	}
}

func IsOnline(userID int64) bool {
	exists, err := config.Global.Red.Exists(context.Background(), onlineKey(userID)).Result()
	if err != nil {
		logger.Errorf("[cache] IsOnline 查询失败: userID=%d, err=%v", userID, err)
		return false
	}
	return exists > 0
}
