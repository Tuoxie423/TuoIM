package models

import "gorm.io/gorm"

type RoomGroup struct {
	gorm.Model
	RoomID int64  `gorm:"column:room_id;not null;comment:房间id" json:"room_id"`
	Name   string `gorm:"column:name;not null;comment:群名称" json:"name"`
	Avatar string `gorm:"column:avatar;comment:群头像" json:"avatar"`
}

func (RoomGroup) TableName() string {
	return "room_group"
}
