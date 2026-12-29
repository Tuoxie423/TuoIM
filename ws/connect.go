package ws

import (
	"net/http"
	"time"

	"ginchat/cache"
	"ginchat/config"
	"ginchat/logger"
	"ginchat/utils"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	maxMessageSize = 4096
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // 上线前要检查请求来源。
	},
}

func heartbeatTimeout() time.Duration {
	return time.Duration(config.Global.Timeout.HeartbeatTimeout) * time.Second
}

func Connect(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	claims, err := utils.NewJWT().ParseAccessToken(token)
	if err != nil {
		logger.Warnf("[WS] 鉴权失败: %v", err)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Warnf("[WS] 升级失败: %v", err)
		return
	}
	logger.Infof("[WS] 连接成功: userID=%d", claims.UserID)

	client := &Client{
		UserID: claims.UserID,
		Conn:   conn,
		Send:   make(chan []byte, 256),
		Done:   make(chan struct{}),
	}
	DefaultHub.Register(client)
	cache.SetOnline(claims.UserID, heartbeatTimeout())

	go client.writePump(cache.GetOfflineMsg(claims.UserID))
	client.readPump()
}

func (c *Client) readPump() {
	defer func() {
		// 同一账号可能开着多个页面，最后一个连接断开才算离线。
		if DefaultHub.Unregister(c) == 0 {
			cache.DelOnline(c.UserID)
		}
		close(c.Done)
		c.Conn.Close()
		logger.Infof("[WS] 连接断开: userID=%d", c.UserID)
	}()

	timeout := heartbeatTimeout()
	c.Conn.SetReadLimit(maxMessageSize)
	c.Conn.SetReadDeadline(time.Now().Add(timeout))

	for {
		if _, _, err := c.Conn.ReadMessage(); err != nil {
			break
		}
		c.Conn.SetReadDeadline(time.Now().Add(timeout))
		cache.SetOnline(c.UserID, timeout)
	}
}

func (c *Client) writePump(offline []string) {
	for i, data := range offline {
		if !c.write([]byte(data)) {
			cache.RestoreOfflineMsg(c.UserID, offline[i:])
			return
		}
	}
	for {
		select {
		case data := <-c.Send:
			if !c.write(data) {
				return
			}
		case <-c.Done:
			return
		}
	}
}

func (c *Client) write(data []byte) bool {
	c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	if err := c.Conn.WriteMessage(websocket.TextMessage, data); err != nil {
		logger.Warnf("[WS] 写失败，关闭连接: userID=%d, err=%v", c.UserID, err)
		c.Conn.Close()
		return false
	}
	return true
}
