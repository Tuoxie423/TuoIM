package models

import "gorm.io/gorm"

// Room 会话表（单聊、群聊统一抽象）
type Room struct {
	gorm.Model
	Type int `gorm:"column:type;not null;comment:房间类型 1群聊 2单聊" json:"type"`
}

func (Room) TableName() string {
	return "room"
}
