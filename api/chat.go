package api

import (
	"strconv"

	"ginchat/service"
	"ginchat/utils"

	"github.com/gin-gonic/gin"
)

var messageService = new(service.MessageService)

// MessageReq 发送消息请求
type MessageReq struct {
	ToUserID int64  `json:"to_user_id"` // 接收者用户 id
	Content  string `json:"content"`    // 消息内容
	Type     int    `json:"type"`       // 消息类型 1文本 2图片...
}

func SendMessage(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}

	var req MessageReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}

	msg, err := messageService.SendMsg(uid, req.ToUserID, req.Content, req.Type)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, msg)
}

func GetHistory(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	roomID, _ := strconv.ParseInt(c.Query("room_id"), 10, 64)
	cursor, _ := strconv.ParseInt(c.Query("cursor"), 10, 64)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if roomID == 0 {
		utils.Error(c, 400, "room_id 不能为空")
		return
	}

	list, hasMore, err := messageService.GetHistory(uid, roomID, cursor, limit)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, gin.H{"list": list, "has_more": hasMore})
}

// GetOrCreateRoomReq 获取/创建房间请求
type GetOrCreateRoomReq struct {
	ToUserID int64 `json:"to_user_id"` // 对方用户 id
}

func GetOrCreateRoom(c *gin.Context) {
	uid, ok := getCurrentUID(c)
	if !ok {
		utils.Error(c, utils.CodeUnauthorized, "未登录")
		return
	}
	var req GetOrCreateRoomReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "参数错误: "+err.Error())
		return
	}
	roomID, err := messageService.GetOrCreateRoom(uid, req.ToUserID)
	if err != nil {
		utils.Fail(c, err)
		return
	}
	utils.Success(c, gin.H{"room_id": roomID})
}
