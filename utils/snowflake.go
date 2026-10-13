package utils

import "github.com/bwmarrin/snowflake"

// idNode 雪花 ID 生成器，由 InitIDGenerator 初始化
var idNode *snowflake.Node

// InitIDGenerator 初始化雪花 ID 生成器；nodeID 取值 0~1023，多实例部署时每个实例必须不同
func InitIDGenerator(nodeID int64) error {
	n, err := snowflake.NewNode(nodeID)
	if err != nil {
		return err
	}
	idNode = n
	return nil
}

// GenID 生成全局唯一、按时间递增的 ID（用作消息 ID，游标分页 id < cursor 依然成立）
func GenID() uint64 {
	return uint64(idNode.Generate().Int64())
}
