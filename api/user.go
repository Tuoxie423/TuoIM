package api

import (
	"errors"

	"github.com/gin-gonic/gin"

	"ginchat/service"
	"ginchat/utils"
)

var userService = new(service.UserService)

type RegisterRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Phone    string `json:"phone"`
}

type LoginRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

func Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	user, err := userService.Register(req.Name, req.Password, req.Phone)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, user)
}

func Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	user, err := userService.Login(req.Phone, req.Password)
	if err != nil {
		var biz *utils.BizError
		if errors.As(err, &biz) {
			utils.Error(c, utils.CodeUnauthorized, biz.Msg)
			return
		}
		utils.Fail(c, err)
		return
	}
	j := utils.NewJWT()
	claims := utils.CreateAccessClaims(int64(user.ID))
	token, err := j.CreateAccessToken(claims)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, gin.H{"token": token, "user": user})
}

func GetUserInfo(c *gin.Context) {
	claimsAny, ok := c.Get("claims")
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	userClaims, ok := claimsAny.(*utils.Claims)
	if !ok {
		utils.Error(c, 500, "凭证解析失败")
		return
	}

	user, err := userService.GetUserByID(userClaims.UserID)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, user)
}

type UpdateUserReq struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Sex    int32  `json:"sex"`
}

func UpdateUserInfo(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	var req UpdateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := userService.UpdateUser(uid, req.Name, req.Avatar, req.Sex); err != nil {
		utils.Fail(c, err)
		return
	}
	utils.SuccessWithMsg(c, "资料已更新")
}
