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

const maxUploadSize = 5 << 20

var allowedImageExt = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
	".webp": true,
}

var allowedImageMime = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

func Upload(c *gin.Context) {
	// 除了图片本身，还要给表单留点空间。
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

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedImageExt[ext] {
		utils.Error(c, 400, "仅支持 jpg/jpeg/png/gif/webp 格式的图片")
		return
	}

	// 后缀可以改，还得看文件内容。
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

	if err := os.MkdirAll("./upload", 0755); err != nil {
		utils.Error(c, 500, "创建目录失败")
		return
	}

	filename := fmt.Sprintf("%d%s", utils.GenID(), ext)
	dst := "./upload/" + filename

	if err := c.SaveUploadedFile(file, dst); err != nil {
		utils.Error(c, 500, "保存失败")
		return
	}

	utils.Success(c, gin.H{"url": "/upload/" + filename})
}
