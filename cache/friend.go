package cache

import (
	"context"
	"fmt"

	"ginchat/config"
	"ginchat/logger"
)

func friendKey(uid int64) string {
	return fmt.Sprintf("friend:%d", uid)
}

func AddFriend(uid1, uid2 int64) {
	ctx := context.Background()
	if err := config.Global.Red.SAdd(ctx, friendKey(uid1), uid2).Err(); err != nil {
		logger.Errorf("[cache] AddFriend 失败: uid1=%d, uid2=%d, err=%v", uid1, uid2, err)
	}
	if err := config.Global.Red.SAdd(ctx, friendKey(uid2), uid1).Err(); err != nil {
		logger.Errorf("[cache] AddFriend 失败: uid1=%d, uid2=%d, err=%v", uid1, uid2, err)
	}
}

func RemoveFriend(uid1, uid2 int64) {
	ctx := context.Background()
	if err := config.Global.Red.SRem(ctx, friendKey(uid1), uid2).Err(); err != nil {
		logger.Errorf("[cache] RemoveFriend 失败: uid1=%d, uid2=%d, err=%v", uid1, uid2, err)
	}
	if err := config.Global.Red.SRem(ctx, friendKey(uid2), uid1).Err(); err != nil {
		logger.Errorf("[cache] RemoveFriend 失败: uid1=%d, uid2=%d, err=%v", uid1, uid2, err)
	}
}

func IsFriend(uid1, uid2 int64) bool {
	res, err := config.Global.Red.SIsMember(context.Background(), friendKey(uid1), uid2).Result()
	if err != nil {
		logger.Errorf("[cache] IsFriend 查询失败: uid1=%d, uid2=%d, err=%v", uid1, uid2, err)
		return false
	}
	return res
}
