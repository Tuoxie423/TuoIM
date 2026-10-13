package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ginchat/cache"
	"ginchat/config"
	"ginchat/models"
	"ginchat/utils"

	"gorm.io/gorm"
)

// MessageService 消息业务逻辑
type MessageService struct{}

// 消息类型
const (
	MsgTypeText  = 1 // 文本
	MsgTypeImage = 2 // 图片（content 为图片 URL）
)

// 历史消息分页条数
const (
	defaultHistoryLimit = 20
	maxHistoryLimit     = 100
)

// newMessage 校验参数并构造待投递的消息（RoomID 由调用方填）
// 入队前就生成雪花 ID 和发送时间，保证推送、接口返回、落库三处的消息 ID 一致
func newMessage(fromUserID int64, content string, msgType int) (models.Message, error) {
	if strings.TrimSpace(content) == "" {
		return models.Message{}, utils.NewBizError("消息内容不能为空")
	}
	if msgType == 0 {
		msgType = MsgTypeText // 不传默认文本
	}
	if msgType != MsgTypeText && msgType != MsgTypeImage {
		return models.Message{}, utils.NewBizError("不支持的消息类型")
	}
	return models.Message{
		ID:         utils.GenID(),
		CreatedAt:  time.Now(),
		FromUserID: fromUserID,
		Content:    content,
		Type:       msgType,
	}, nil
}

// SendMsg 发送单聊消息：校验好友 → 找到/创建房间 → 入管道
func (s *MessageService) SendMsg(fromUserID, toUserID int64, content string, msgType int) (*models.Message, error) {
	msg, err := newMessage(fromUserID, content, msgType)
	if err != nil {
		return nil, err
	}

	// ① 校验双向好友关系（先查 Redis，miss 回查 MySQL）
	if !s.isMutualFriend(fromUserID, toUserID) {
		return nil, utils.NewBizError("对方不是你的好友")
	}

	// ② 找到/创建单聊房间
	roomID, err := s.getOrCreateFriendRoom(fromUserID, toUserID)
	if err != nil {
		return nil, err
	}

	// ③ 入管道（异步：推送 + 攒批落库）
	msg.RoomID = roomID
	if err := enqueue(messageTask{Msg: msg, ToUserIDs: []int64{toUserID}}); err != nil {
		return nil, err
	}
	return &msg, nil
}

// isMutualFriend 双向好友校验（Redis 缓存 + MySQL 兜底）
func (s *MessageService) isMutualFriend(fromUID, toUID int64) bool {
	// 先查 Redis 缓存
	if cache.IsFriend(fromUID, toUID) && cache.IsFriend(toUID, fromUID) {
		return true
	}
	// Redis miss（可能重启丢了），回查 MySQL
	var count int64
	config.Global.DB.Model(&models.UserFriend{}).
		Where("(uid = ? AND friend_uid = ? AND is_deleted = ?) OR (uid = ? AND friend_uid = ? AND is_deleted = ?)",
			fromUID, toUID, false, toUID, fromUID, false).
		Count(&count)
	if count == 2 {
		cache.AddFriend(fromUID, toUID) // 回填缓存
		return true
	}
	return false
}

// friendRoomKey 单聊房间唯一 key：两个 uid 排序后拼接，小的在前，保证同一对好友 key 一致
func friendRoomKey(uid1, uid2 int64) (int64, int64, string) {
	a, b := uid1, uid2
	if a > b {
		a, b = b, a
	}
	return a, b, fmt.Sprintf("%d_%d", a, b)
}

// GetOrCreateRoom 获取或创建与对方的单聊房间（接口入口）
// 房间已存在直接返回（删好友后仍能查看历史）；首次建房要求双向好友
func (s *MessageService) GetOrCreateRoom(uid, toUID int64) (int64, error) {
	if uid == toUID {
		return 0, utils.NewBizError("不能和自己建立会话")
	}
	_, _, roomKey := friendRoomKey(uid, toUID)
	var rf models.RoomFriend
	err := config.Global.DB.Where("room_key = ?", roomKey).First(&rf).Error
	if err == nil {
		return rf.RoomID, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}
	if !s.isMutualFriend(uid, toUID) {
		return 0, utils.NewBizError("对方不是你的好友")
	}
	return s.getOrCreateFriendRoom(uid, toUID)
}

// getOrCreateFriendRoom 找到或创建单聊房间（room_key 唯一，保证同一对好友只有一个房间）
func (s *MessageService) getOrCreateFriendRoom(uid1, uid2 int64) (int64, error) {
	a, b, roomKey := friendRoomKey(uid1, uid2)

	var rf models.RoomFriend
	err := config.Global.DB.Where("room_key = ?", roomKey).First(&rf).Error
	if err == nil {
		return rf.RoomID, nil // 房间已存在
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err // 查询出错
	}

	// 房间不存在：room + room_friend 放在一个事务里创建，失败不会留下孤儿 room
	err = config.Global.DB.Transaction(func(tx *gorm.DB) error {
		room := models.Room{Type: 2} // 2 = 单聊
		if err := tx.Create(&room).Error; err != nil {
			return err
		}
		rf = models.RoomFriend{
			RoomID:  int64(room.ID),
			UID1:    a,
			UID2:    b,
			RoomKey: roomKey,
		}
		return tx.Create(&rf).Error
	})
	if err == nil {
		return rf.RoomID, nil
	}
	if utils.IsDuplicateKey(err) {
		// 并发建房：对方请求先建好了（本事务已回滚），直接查已有房间
		if err := config.Global.DB.Where("room_key = ?", roomKey).First(&rf).Error; err != nil {
			return 0, err
		}
		return rf.RoomID, nil
	}
	return 0, err
}

// GetHistory 拉取会话的历史消息（游标分页，倒序）
func (s *MessageService) GetHistory(uid, roomID, cursor int64, limit int) ([]models.Message, bool, error) {
	if limit <= 0 {
		limit = defaultHistoryLimit
	} else if limit > maxHistoryLimit {
		limit = maxHistoryLimit
	}

	// 权限校验：单聊查 room_friend，群聊查 group_member
	var room models.Room
	if err := config.Global.DB.First(&room, roomID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, utils.NewBizError("会话不存在")
		}
		return nil, false, err
	}
	if room.Type == 1 { // 群聊
		var member models.GroupMember
		if err := config.Global.DB.Where("group_id = ? AND uid = ?", roomID, uid).First(&member).Error; err != nil {
			return nil, false, utils.NewBizError("无权访问该会话")
		}
	} else { // 单聊
		var rf models.RoomFriend
		if err := config.Global.DB.Where("room_id = ? AND (uid1 = ? OR uid2 = ?)", roomID, uid, uid).First(&rf).Error; err != nil {
			return nil, false, utils.NewBizError("无权访问该会话")
		}
	}

	query := config.Global.DB.Where("room_id = ?", roomID)
	if cursor > 0 {
		query = query.Where("id < ?", cursor) // 游标：查更早的消息
	}

	var msgs []models.Message
	if err := query.Order("id DESC").Limit(limit + 1).Find(&msgs).Error; err != nil {
		return nil, false, err
	}

	// 多查一条，判断是否还有更早的消息
	hasMore := len(msgs) > limit
	if hasMore {
		msgs = msgs[:limit]
	}
	return msgs, hasMore, nil
}
