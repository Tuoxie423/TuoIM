package api

import (
	"github.com/gin-gonic/gin"

	"ginchat/utils"
)

func Index(c *gin.Context) {
	utils.Success(c, gin.H{"message": "welcome!"})
}
