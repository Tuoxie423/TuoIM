package models

import (
	"time"

	"gorm.io/gorm"
)

type Message struct {
	// 消息 ID 太长，传给前端时用字符串，免得丢精度。
	ID         uint64         `gorm:"primaryKey" json:"id,string"`
	CreatedAt  time.Time      `json:"CreatedAt"`
	UpdatedAt  time.Time      `json:"-"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
	RoomID     int64          `gorm:"column:room_id;not null;index:idx_room_id;comment:会话id" json:"room_id"`
	FromUserID int64          `gorm:"column:from_user_id;not null;comment:发送者id" json:"from_user_id"`
	Content    string         `gorm:"column:content" json:"content"`
	Type       int            `gorm:"column:type;default:1;comment:消息类型 1文本 2图片" json:"type"`
}

func (Message) TableName() string {
	return "message"
}
