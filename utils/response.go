package utils

import (
	"errors"
	"net/http"

	"ginchat/logger"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

func Success(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Response{Code: 0, Msg: "ok", Data: data})
}

func SuccessWithMsg(c *gin.Context, msg string) {
	c.JSON(http.StatusOK, Response{Code: 0, Msg: msg})
}

func Error(c *gin.Context, code int, msg string) {
	c.JSON(httpStatusOf(code), Response{Code: code, Msg: msg})
}

// 只把业务错误告诉用户，内部错误留在日志里。
func Fail(c *gin.Context, err error) {
	var biz *BizError
	if errors.As(err, &biz) {
		Error(c, 400, biz.Msg)
		return
	}
	logger.Errorf("[API] %s %s 内部错误: %v", c.Request.Method, c.Request.URL.Path, err)
	Error(c, 500, "服务器内部错误")
}

func httpStatusOf(code int) int {
	switch {
	case code == CodeSuccess:
		return http.StatusOK
	case code >= 40100 && code <= 40199:
		return http.StatusUnauthorized
	case code >= 400 && code <= 499:
		return http.StatusBadRequest
	case code >= 500:
		return http.StatusInternalServerError
	default:
		return http.StatusOK
	}
}
