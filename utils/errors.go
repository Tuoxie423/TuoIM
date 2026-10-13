package utils

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

// BizError 业务错误：错误信息可以直接展示给用户（参数不合法、无权限、状态不对等）
// 其他错误（数据库、Redis 等）视为内部错误，不把原始信息返回给前端
type BizError struct {
	Msg string
}

func (e *BizError) Error() string { return e.Msg }

// NewBizError 创建业务错误
func NewBizError(msg string) error {
	return &BizError{Msg: msg}
}

// IsDuplicateKey 是否为 MySQL 唯一键冲突（Error 1062）
func IsDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
