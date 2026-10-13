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
	writeWait      = 10 * time.Second // 单条消息写超时：对端不读数据时不会无限阻塞 writePump
	maxMessageSize = 4096             // 客户端只通过 WS 发心跳，单条消息上限 4KB，防止超大帧占满内存
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // TODO: 生产环境限制来源
	},
}

// heartbeatTimeout 心跳超时：超过这么久没收到客户端任何消息就判定掉线，也是在线状态的 TTL
func heartbeatTimeout() time.Duration {
	return time.Duration(config.Global.Timeout.HeartbeatTimeout) * time.Second
}

// Connect 建立 WebSocket 连接（HTTP 升级）
func Connect(w http.ResponseWriter, r *http.Request) {
	// ① 从 URL query 解析 token（WebSocket 不能用 header）
	token := r.URL.Query().Get("token")
	claims, err := utils.NewJWT().ParseAccessToken(token)
	if err != nil {
		logger.Warnf("[WS] 鉴权失败: %v", err)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	// ② 升级连接
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Warnf("[WS] 升级失败: %v", err)
		return
	}
	logger.Infof("[WS] 连接成功: userID=%d", claims.UserID)

	// ③ 创建 Client 并注册
	client := &Client{
		UserID: claims.UserID,
		Conn:   conn,
		Send:   make(chan []byte, 256),
		Done:   make(chan struct{}),
	}
	DefaultHub.Register(client)
	cache.SetOnline(claims.UserID, heartbeatTimeout())

	// ④ 读写分离：writePump 单独 goroutine（先补推离线消息，再消费 Send），readPump 独占读
	go client.writePump(cache.GetOfflineMsg(claims.UserID))
	client.readPump()
}

// readPump 读循环（独占读；应用层心跳：收到任何消息续命，超时判死）
func (c *Client) readPump() {
	defer func() {
		// 先从 Hub 移除，之后的推送不会再投到这个连接
		if DefaultHub.Unregister(c) == 0 {
			// 该用户已没有任何连接才标记离线：多端登录、断线重连时，旧连接超时不会误删新连接的在线状态
			cache.DelOnline(c.UserID)
		}
		close(c.Done) // 通知 writePump 退出
		c.Conn.Close()
		logger.Infof("[WS] 连接断开: userID=%d", c.UserID)
	}()

	timeout := heartbeatTimeout()
	c.Conn.SetReadLimit(maxMessageSize)
	c.Conn.SetReadDeadline(time.Now().Add(timeout)) // 读超时

	for {
		if _, _, err := c.Conn.ReadMessage(); err != nil {
			break // 超时/断开 → defer 清理
		}
		// 收到任何消息（含心跳）→ 续命：延长读超时，并给 Redis 在线状态续期
		c.Conn.SetReadDeadline(time.Now().Add(timeout))
		cache.SetOnline(c.UserID, timeout)
	}
}

// writePump 写循环：先补推离线消息，再持续消费 Send，监听 Done 退出
func (c *Client) writePump(offline []string) {
	for i, data := range offline {
		if !c.write([]byte(data)) {
			cache.RestoreOfflineMsg(c.UserID, offline[i:]) // 没推出去的放回离线队列，下次上线再推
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

// write 带超时写一条消息；失败就关闭连接（readPump 随即读出错，负责注销清理）
func (c *Client) write(data []byte) bool {
	c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
	if err := c.Conn.WriteMessage(websocket.TextMessage, data); err != nil {
		logger.Warnf("[WS] 写失败，关闭连接: userID=%d, err=%v", c.UserID, err)
		c.Conn.Close()
		return false
	}
	return true
}
