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

type MessageService struct{}

const (
	MsgTypeText  = 1
	MsgTypeImage = 2
)

const (
	defaultHistoryLimit = 20
	maxHistoryLimit     = 100
)

func newMessage(fromUserID int64, content string, msgType int) (models.Message, error) {
	if strings.TrimSpace(content) == "" {
		return models.Message{}, utils.NewBizError("消息内容不能为空")
	}
	if msgType == 0 {
		msgType = MsgTypeText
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

func (s *MessageService) SendMsg(fromUserID, toUserID int64, content string, msgType int) (*models.Message, error) {
	msg, err := newMessage(fromUserID, content, msgType)
	if err != nil {
		return nil, err
	}

	if !s.isMutualFriend(fromUserID, toUserID) {
		return nil, utils.NewBizError("对方不是你的好友")
	}

	roomID, err := s.getOrCreateFriendRoom(fromUserID, toUserID)
	if err != nil {
		return nil, err
	}

	msg.RoomID = roomID
	if err := enqueue(messageTask{Msg: msg, ToUserIDs: []int64{toUserID}}); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (s *MessageService) isMutualFriend(fromUID, toUID int64) bool {
	if cache.IsFriend(fromUID, toUID) && cache.IsFriend(toUID, fromUID) {
		return true
	}
	var count int64
	config.Global.DB.Model(&models.UserFriend{}).
		Where("(uid = ? AND friend_uid = ? AND is_deleted = ?) OR (uid = ? AND friend_uid = ? AND is_deleted = ?)",
			fromUID, toUID, false, toUID, fromUID, false).
		Count(&count)
	if count == 2 {
		cache.AddFriend(fromUID, toUID)
		return true
	}
	return false
}

// 先把两个 ID 排好，谁发起聊天都能找到同一个房间。
func friendRoomKey(uid1, uid2 int64) (int64, int64, string) {
	a, b := uid1, uid2
	if a > b {
		a, b = b, a
	}
	return a, b, fmt.Sprintf("%d_%d", a, b)
}

// 删了好友也能看以前的消息，只有新建房间才要求互为好友。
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

func (s *MessageService) getOrCreateFriendRoom(uid1, uid2 int64) (int64, error) {
	a, b, roomKey := friendRoomKey(uid1, uid2)

	var rf models.RoomFriend
	err := config.Global.DB.Where("room_key = ?", roomKey).First(&rf).Error
	if err == nil {
		return rf.RoomID, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	err = config.Global.DB.Transaction(func(tx *gorm.DB) error {
		room := models.Room{Type: 2}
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
		// 双方同时发起聊天时，另一边可能已经建好了房间。
		if err := config.Global.DB.Where("room_key = ?", roomKey).First(&rf).Error; err != nil {
			return 0, err
		}
		return rf.RoomID, nil
	}
	return 0, err
}

func (s *MessageService) GetHistory(uid, roomID, cursor int64, limit int) ([]models.Message, bool, error) {
	if limit <= 0 {
		limit = defaultHistoryLimit
	} else if limit > maxHistoryLimit {
		limit = maxHistoryLimit
	}

	var room models.Room
	if err := config.Global.DB.First(&room, roomID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, utils.NewBizError("会话不存在")
		}
		return nil, false, err
	}
	if room.Type == 1 {
		var member models.GroupMember
		if err := config.Global.DB.Where("group_id = ? AND uid = ?", roomID, uid).First(&member).Error; err != nil {
			return nil, false, utils.NewBizError("无权访问该会话")
		}
	} else {
		var rf models.RoomFriend
		if err := config.Global.DB.Where("room_id = ? AND (uid1 = ? OR uid2 = ?)", roomID, uid, uid).First(&rf).Error; err != nil {
			return nil, false, utils.NewBizError("无权访问该会话")
		}
	}

	query := config.Global.DB.Where("room_id = ?", roomID)
	if cursor > 0 {
		query = query.Where("id < ?", cursor)
	}

	var msgs []models.Message
	if err := query.Order("id DESC").Limit(limit + 1).Find(&msgs).Error; err != nil {
		return nil, false, err
	}

	// 多查一条，看看还有没有更早的消息。
	hasMore := len(msgs) > limit
	if hasMore {
		msgs = msgs[:limit]
	}
	return msgs, hasMore, nil
}
