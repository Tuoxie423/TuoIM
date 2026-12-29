package models

import "gorm.io/gorm"

type GroupMember struct {
	gorm.Model
	GroupID int64 `gorm:"column:group_id;not null;uniqueIndex:idx_group_uid;comment:群id(room.id，即群聊会话id)" json:"group_id"`
	UID     int64 `gorm:"column:uid;not null;uniqueIndex:idx_group_uid;comment:成员uid" json:"uid"`
	Role    int   `gorm:"column:role;not null;comment:成员角色 1群主 2管理员 3普通成员" json:"role"`
}

func (GroupMember) TableName() string {
	return "group_member"
}
