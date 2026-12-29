package api

import (
	"ginchat/service"
	"ginchat/utils"

	"github.com/gin-gonic/gin"
)

var friendService = new(service.FriendService)

func getCurrentUID(c *gin.Context) (int64, bool) {
	claimsAny, ok := c.Get("claims")
	if !ok {
		return 0, false
	}
	claims, ok := claimsAny.(*utils.Claims)
	if !ok {
		return 0, false
	}
	return claims.UserID, true
}

type ApplyFriendReq struct {
	ToUserID int64  `json:"to_user_id"`
	Msg      string `json:"msg"`
}

type AgreeReq struct {
	ApplyUID int64 `json:"apply_uid"`
}

type DeleteFriendReq struct {
	FriendUID int64 `json:"friend_uid"`
}

func SearchUser(c *gin.Context) {
	phone := c.Query("phone")
	if phone == "" {
		utils.Error(c, 400, "手机号不能为空")
		return
	}
	user, err := friendService.SearchUser(phone)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, user)
}

func ApplyFriend(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	var req ApplyFriendReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := friendService.ApplyFriend(uid, req.ToUserID, req.Msg); err != nil {
		utils.Fail(c, err)
		return
	}
	utils.SuccessWithMsg(c, "好友申请已发送")
}

func AgreeFriend(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	var req AgreeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := friendService.AgreeFriend(uid, req.ApplyUID); err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, nil)
}

func RejectFriend(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	var req AgreeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := friendService.RejectFriend(uid, req.ApplyUID); err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, nil)
}

func GetApplyList(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	list, err := friendService.GetApplyList(uid)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, list)
}

func GetFriendList(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	list, err := friendService.GetFriendList(uid)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, list)
}

func UnreadApplyNum(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	num, err := friendService.UnreadApplyNum(uid)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, num)
}

func DeleteFriend(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	var req DeleteFriendReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := friendService.DeleteFriend(uid, req.FriendUID); err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, nil)
}
