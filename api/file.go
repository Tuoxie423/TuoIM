package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ginchat/utils"

	"github.com/gin-gonic/gin"
)

// maxUploadSize 单个图片最大 5MB
const maxUploadSize = 5 << 20

// allowedImageExt 允许上传的图片扩展名
var allowedImageExt = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
	".webp": true,
}

// allowedImageMime 允许上传的图片 MIME 类型（与 http.DetectContentType 的结果匹配）
var allowedImageMime = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

// Upload godoc
// @Summary      上传图片
// @Tags         文件
// @Accept       multipart/form-data
// @Produce      json
// @Param        Authorization header string true "Bearer token"
// @Param        file formData file true "图片文件"
// @Success      200 {object} utils.Response
// @Router       /file/upload [post]
func Upload(c *gin.Context) {
	// 限制请求体大小（多留 1MB 给 multipart 表单头），超限直接读失败，防止大文件写满磁盘
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadSize+1<<20)
	file, err := c.FormFile("file")
	if err != nil {
		utils.Error(c, 400, "文件上传失败（图片不能超过 5MB）")
		return
	}
	if file.Size > maxUploadSize {
		utils.Error(c, 400, "图片不能超过 5MB")
		return
	}

	// 扩展名校验：快速拒绝明显非图片的文件
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedImageExt[ext] {
		utils.Error(c, 400, "仅支持 jpg/jpeg/png/gif/webp 格式的图片")
		return
	}

	// 内容嗅探校验：防止把非图片文件改名成 .jpg 上传
	f, err := file.Open()
	if err != nil {
		utils.Error(c, 400, "文件读取失败")
		return
	}
	head := make([]byte, 512)
	n, _ := f.Read(head)
	f.Close()
	if !allowedImageMime[http.DetectContentType(head[:n])] {
		utils.Error(c, 400, "文件内容不是图片")
		return
	}

	// 确保 upload 目录存在
	if err := os.MkdirAll("./upload", 0755); err != nil {
		utils.Error(c, 500, "创建目录失败")
		return
	}

	// 唯一文件名（雪花 ID，并发上传也不会重名覆盖）
	filename := fmt.Sprintf("%d%s", utils.GenID(), ext)
	dst := "./upload/" + filename

	if err := c.SaveUploadedFile(file, dst); err != nil {
		utils.Error(c, 500, "保存失败")
		return
	}

	utils.Success(c, gin.H{"url": "/upload/" + filename})
}
