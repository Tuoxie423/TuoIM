package utils

import (
	"errors"
	"strings"

	"ginchat/config"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type JWT struct {
	AccessTokenSecret []byte
}

var (
	TokenExpired error = errors.New("token expired")
	TokenInvalid error = errors.New("couldn't handle this token")
)

func NewJWT() *JWT {
	return &JWT{
		AccessTokenSecret: []byte(config.Global.Jwt.AccessTokenSecret),
	}
}

// GetAccessToken 从 Authorization 头读取并解析 Bearer token
func GetAccessToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	// 格式：Bearer <token>
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return parts[1]
	}
	return ""
}

func (j *JWT) CreateAccessToken(claims *Claims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(j.AccessTokenSecret)
}

// ParseAccessToken 解析并校验 access token
func (j *JWT) ParseAccessToken(tokenString string) (*Claims, error) {
	return j.parseToken(tokenString, j.AccessTokenSecret)
}

// parseToken 通用解析逻辑：验签 + 校验 claims，并把 jwt 错误映射成项目自己的错误
func (j *JWT) parseToken(tokenString string, secret []byte) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		return secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})) // 只接受 HS256，防止算法替换攻击
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, TokenExpired
		}
		return nil, TokenInvalid
	}
	if !token.Valid {
		return nil, TokenInvalid
	}
	return claims, nil
}
