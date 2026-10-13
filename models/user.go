package models

import "gorm.io/gorm"

type UserBasic struct {
	gorm.Model
	Name     string `gorm:"column:name" json:"name"`
	PassWord string `gorm:"column:password" json:"-"`
	Phone    string `gorm:"column:phone;size:20;uniqueIndex" json:"phone"` // 格式在 service.Register 校验
	Avatar   string `gorm:"column:avatar" json:"avatar"`                   //头像
	Sex      int32  `gorm:"column:sex;default:3;comment:性别 1男 2女 3未知" json:"sex"`
	Status   int32  `gorm:"column:status;default:1;comment:账号状态 1正常 2禁用" json:"status"`
}

func (table *UserBasic) TableName() string {
	return "user_basic"
}
