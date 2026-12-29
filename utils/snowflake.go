package utils

import "github.com/bwmarrin/snowflake"

var idNode *snowflake.Node

func InitIDGenerator(nodeID int64) error {
	n, err := snowflake.NewNode(nodeID)
	if err != nil {
		return err
	}
	idNode = n
	return nil
}

func GenID() uint64 {
	return uint64(idNode.Generate().Int64())
}
