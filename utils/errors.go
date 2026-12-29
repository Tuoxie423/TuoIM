package utils

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

type BizError struct {
	Msg string
}

func (e *BizError) Error() string { return e.Msg }

func NewBizError(msg string) error {
	return &BizError{Msg: msg}
}

func IsDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
