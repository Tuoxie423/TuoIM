package ws

import (
	"sync"

	"ginchat/logger"

	"github.com/gorilla/websocket"
)

// Client 一个 WebSocket 连接
type Client struct {
	UserID int64
	Conn   *websocket.Conn
	Send   chan []byte   // 写缓冲，避免并发写
	Done   chan struct{} // 连接关闭信号
}

// Hub 管理所有连接（userID → 连接列表，支持一个用户多设备）
type Hub struct {
	clients map[int64][]*Client
	mu      sync.RWMutex
}

// NewHub 创建 Hub
func NewHub() *Hub {
	return &Hub{clients: make(map[int64][]*Client)}
}

// DefaultHub 全局 Hub 实例
var DefaultHub = NewHub()

// Register 注册连接
func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c.UserID] = append(h.clients[c.UserID], c)
}

// Unregister 注销连接，返回该用户剩余的连接数
func (h *Hub) Unregister(c *Client) int {
	h.mu.Lock()
	defer h.mu.Unlock()

	list := h.clients[c.UserID]
	for i, item := range list {
		if item == c {
			h.clients[c.UserID] = append(list[:i], list[i+1:]...)
			break
		}
	}
	remain := len(h.clients[c.UserID])
	if remain == 0 {
		delete(h.clients, c.UserID)
	}
	return remain
}

// Push 推送给某用户在本机的所有连接，返回成功投递的连接数（0 表示该用户没有可用连接，调用方应存离线）
// 非阻塞：某个连接写缓冲已满（客户端读得太慢）就直接踢掉，不让一个慢连接拖住整个分发器
func (h *Hub) Push(userID int64, data []byte) int {
	// 在锁内复制一份连接列表：Unregister 会原地挪动底层数组，解锁后直接遍历原切片会有数据竞争
	h.mu.RLock()
	list := append([]*Client(nil), h.clients[userID]...)
	h.mu.RUnlock()

	sent := 0
	for _, c := range list {
		select {
		case <-c.Done: // 连接已关闭，跳过
			continue
		default:
		}
		select {
		case c.Send <- data:
			sent++
		default:
			logger.Warnf("[WS] 写缓冲已满，踢掉慢连接: userID=%d", userID)
			c.Conn.Close() // readPump 随即读出错，走正常的注销清理流程
		}
	}
	return sent
}
