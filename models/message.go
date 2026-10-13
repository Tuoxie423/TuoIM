package models

import (
	"time"

	"gorm.io/gorm"
)

// Message 消息表
// ID 由雪花算法在入队前生成（不依赖数据库自增），推送、接口返回、落库三处的 ID 一致
type Message struct {
	// 序列化为字符串：雪花 ID 超出 JS Number 的安全整数范围（2^53），按数字传会丢精度
	ID         uint64         `gorm:"primaryKey" json:"id,string"`
	CreatedAt  time.Time      `json:"CreatedAt"` // 字段名沿用 gorm.Model 的序列化结果，前端按 CreatedAt 读取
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
