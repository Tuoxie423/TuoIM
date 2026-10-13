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

// SetOnline 标记用户在线并设置 TTL；连接每收到一条消息（含心跳）就调用一次续期，
// 进程崩溃等没来得及 DelOnline 的情况，最多 ttl 后自动过期
// 缓存失败降级：记日志，不影响主流程
func SetOnline(userID int64, ttl time.Duration) {
	if err := config.Global.Red.Set(context.Background(), onlineKey(userID), 1, ttl).Err(); err != nil {
		logger.Errorf("[cache] SetOnline 失败: userID=%d, err=%v", userID, err)
	}
}

// DelOnline 移除用户在线状态
func DelOnline(userID int64) {
	if err := config.Global.Red.Del(context.Background(), onlineKey(userID)).Err(); err != nil {
		logger.Errorf("[cache] DelOnline 失败: userID=%d, err=%v", userID, err)
	}
}

// IsOnline 判断用户是否在线（查询失败降级为「不在线」）
func IsOnline(userID int64) bool {
	exists, err := config.Global.Red.Exists(context.Background(), onlineKey(userID)).Result()
	if err != nil {
		logger.Errorf("[cache] IsOnline 查询失败: userID=%d, err=%v", userID, err)
		return false
	}
	return exists > 0
}
