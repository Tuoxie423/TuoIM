package cache

import (
	"context"
	"fmt"

	"ginchat/config"
	"ginchat/logger"

	"github.com/go-redis/redis/v8"
)

const (
	failMsgKey = "fail_msg"
	deadMsgKey = "fail_msg:dead"
)

func offlineKey(userID int64) string {
	return fmt.Sprintf("offline:%d", userID)
}

func SaveOfflineMsg(userID int64, msgJSON []byte) {
	if err := config.Global.Red.RPush(context.Background(), offlineKey(userID), msgJSON).Err(); err != nil {
		logger.Errorf("[cache] SaveOfflineMsg 失败: userID=%d, err=%v", userID, err)
	}
}

// 读取和清空放在同一个事务里，免得把刚到的消息也删了。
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

func RestoreOfflineMsg(userID int64, msgs []string) {
	if len(msgs) == 0 {
		return
	}
	// LPUSH 会颠倒顺序，所以这里倒着放。
	vals := make([]any, 0, len(msgs))
	for i := len(msgs) - 1; i >= 0; i-- {
		vals = append(vals, msgs[i])
	}
	if err := config.Global.Red.LPush(context.Background(), offlineKey(userID), vals...).Err(); err != nil {
		logger.Errorf("[cache] RestoreOfflineMsg 失败: userID=%d, 条数=%d, err=%v", userID, len(msgs), err)
	}
}

func SaveFailMsg(msgJSON []byte) {
	if err := config.Global.Red.RPush(context.Background(), failMsgKey, msgJSON).Err(); err != nil {
		logger.Errorf("[cache] SaveFailMsg 失败: err=%v", err)
	}
}

func GetFailMsg(n int64) []string {
	list, err := config.Global.Red.LRange(context.Background(), failMsgKey, 0, n-1).Result()
	if err != nil {
		logger.Errorf("[cache] GetFailMsg 查询失败: err=%v", err)
		return nil
	}
	return list
}

func RemoveFailMsg(msgJSON string) {
	if err := config.Global.Red.LRem(context.Background(), failMsgKey, 0, msgJSON).Err(); err != nil {
		logger.Errorf("[cache] RemoveFailMsg 失败: err=%v", err)
	}
}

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
