package models

import "gorm.io/gorm"

// GroupMember 群成员表（退群/踢人做物理删除，否则软删除的旧记录会占住唯一索引，导致无法再次入群）
type GroupMember struct {
	gorm.Model
	GroupID int64 `gorm:"column:group_id;not null;uniqueIndex:idx_group_uid;comment:群id(room.id，即群聊会话id)" json:"group_id"`
	UID     int64 `gorm:"column:uid;not null;uniqueIndex:idx_group_uid;comment:成员uid" json:"uid"`
	Role    int   `gorm:"column:role;not null;comment:成员角色 1群主 2管理员 3普通成员" json:"role"`
}

func (GroupMember) TableName() string {
	return "group_member"
}
