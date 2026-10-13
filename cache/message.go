package cache

import (
	"context"
	"fmt"

	"ginchat/config"
	"ginchat/logger"

	"github.com/go-redis/redis/v8"
)

const (
	failMsgKey = "fail_msg"      // 落库失败消息的死信队列
	deadMsgKey = "fail_msg:dead" // 多次重试仍失败/数据损坏的消息，不再自动重试，留给人工处理
)

func offlineKey(userID int64) string {
	return fmt.Sprintf("offline:%d", userID)
}

// SaveOfflineMsg 存离线消息（失败降级）
func SaveOfflineMsg(userID int64, msgJSON []byte) {
	if err := config.Global.Red.RPush(context.Background(), offlineKey(userID), msgJSON).Err(); err != nil {
		logger.Errorf("[cache] SaveOfflineMsg 失败: userID=%d, err=%v", userID, err)
	}
}

// GetOfflineMsg 拉取并清空离线消息
// LRANGE + DEL 放在同一个 MULTI 事务里原子执行，避免两步之间新 RPUSH 的消息被一起删掉
func GetOfflineMsg(userID int64) []string {
	ctx := context.Background()
	key := offlineKey(userID)
	var list *redis.StringSliceCmd
	if _, err := config.Global.Red.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		list = pipe.LRange(ctx, key, 0, -1)
		pipe.Del(ctx, key)
		return nil
	}); err != nil {
		logger.Errorf("[cache] GetOfflineMsg 查询失败: userID=%d, err=%v", userID, err)
		return nil
	}
	return list.Val()
}

// RestoreOfflineMsg 补推中途失败时，把没推出去的消息按原顺序放回离线队列队头，下次上线再推
func RestoreOfflineMsg(userID int64, msgs []string) {
	if len(msgs) == 0 {
		return
	}
	// LPUSH 会把参数逆序插到队头，所以倒着传，保持原有顺序
	vals := make([]any, 0, len(msgs))
	for i := len(msgs) - 1; i >= 0; i-- {
		vals = append(vals, msgs[i])
	}
	if err := config.Global.Red.LPush(context.Background(), offlineKey(userID), vals...).Err(); err != nil {
		logger.Errorf("[cache] RestoreOfflineMsg 失败: userID=%d, 条数=%d, err=%v", userID, len(msgs), err)
	}
}

// SaveFailMsg 落库失败的消息（死信队列，定时重试）
func SaveFailMsg(msgJSON []byte) {
	if err := config.Global.Red.RPush(context.Background(), failMsgKey, msgJSON).Err(); err != nil {
		logger.Errorf("[cache] SaveFailMsg 失败: err=%v", err)
	}
}

// GetFailMsg 获取死信队列队头最多 n 条消息（每轮只取一批，避免积压时一次拉全量）
func GetFailMsg(n int64) []string {
	list, err := config.Global.Red.LRange(context.Background(), failMsgKey, 0, n-1).Result()
	if err != nil {
		logger.Errorf("[cache] GetFailMsg 查询失败: err=%v", err)
		return nil
	}
	return list
}

// RemoveFailMsg 删除一条失败消息（重试成功后）
func RemoveFailMsg(msgJSON string) {
	if err := config.Global.Red.LRem(context.Background(), failMsgKey, 0, msgJSON).Err(); err != nil {
		logger.Errorf("[cache] RemoveFailMsg 失败: err=%v", err)
	}
}

// MoveFailMsgToDead 把一条死信移入 dead 队列，不再自动重试
func MoveFailMsgToDead(msgJSON string) {
	ctx := context.Background()
	if _, err := config.Global.Red.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.LRem(ctx, failMsgKey, 0, msgJSON)
		pipe.RPush(ctx, deadMsgKey, msgJSON)
		return nil
	}); err != nil {
		logger.Errorf("[cache] MoveFailMsgToDead 失败: err=%v", err)
	}
}
