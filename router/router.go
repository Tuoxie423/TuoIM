package router

import (
	"github.com/gin-gonic/gin"

	"ginchat/api"
	"ginchat/logger"
	"ginchat/middleware"
)

func Router() *gin.Engine {
	r := gin.New()
	gin.SetMode(gin.ReleaseMode)
	r.Use(logger.GinMiddleware())
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	// 知道图片地址就能访问，不用登录。
	r.Static("/upload", "./upload")

	publicGroup := r.Group("/api")
	{
		publicGroup.GET("/index", api.Index)

		publicGroup.POST("/login", api.Login)
		publicGroup.POST("/register", api.Register)
	}

	users := publicGroup.Group("/users")
	users.Use(middleware.JWTAuth())
	{
		users.GET("/info", api.GetUserInfo)
		users.PUT("/info", api.UpdateUserInfo)
		users.GET("/search", api.SearchUser)
	}

	friend := publicGroup.Group("/friend")
	friend.Use(middleware.JWTAuth())
	{
		friend.POST("/apply", api.ApplyFriend)
		friend.POST("/agree", api.AgreeFriend)
		friend.POST("/reject", api.RejectFriend)
		friend.DELETE("/delete", api.DeleteFriend)
		friend.GET("/applyList", api.GetApplyList)
		friend.GET("/list", api.GetFriendList)
		friend.GET("/unreadNum", api.UnreadApplyNum)
	}

	chat := publicGroup.Group("/chat")
	chat.Use(middleware.JWTAuth())
	{
		chat.POST("/send", api.SendMessage)
		chat.GET("/history", api.GetHistory)
	}

	room := publicGroup.Group("/room")
	room.Use(middleware.JWTAuth())
	{
		room.POST("/get_or_create", api.GetOrCreateRoom)
	}

	group := publicGroup.Group("/group")
	group.Use(middleware.JWTAuth())
	{
		group.POST("/create", api.CreateGroup)
		group.POST("/send", api.SendGroupMsg)
		group.POST("/add", api.AddGroupMember)
		group.POST("/remove", api.RemoveGroupMember)
		group.POST("/quit", api.QuitGroup)
		group.POST("/update", api.UpdateGroup)
		group.GET("/members", api.GetGroupMemberList)
		group.GET("/list", api.GetMyGroups)
	}

	file := publicGroup.Group("/file")
	file.Use(middleware.JWTAuth())
	{
		file.POST("/upload", api.Upload)
	}

	return r
}
