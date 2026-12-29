package utils

import (
	"time"

	"ginchat/config"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	jwt.RegisteredClaims
	UserID int64 `json:"user_id"`
}

func CreateAccessClaims(userID int64) *Claims {
	now := time.Now()
	return &Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(config.Global.Jwt.AccessExpireTime) * time.Second)),
		},
		UserID: userID,
	}
}
