package ws

import (
	"sync"

	"ginchat/logger"

	"github.com/gorilla/websocket"
)

type Client struct {
	UserID int64
	Conn   *websocket.Conn
	Send   chan []byte
	Done   chan struct{}
}

type Hub struct {
	clients map[int64][]*Client
	mu      sync.RWMutex
}

func NewHub() *Hub {
	return &Hub{clients: make(map[int64][]*Client)}
}

var DefaultHub = NewHub()

func (h *Hub) Register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c.UserID] = append(h.clients[c.UserID], c)
}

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

func (h *Hub) Push(userID int64, data []byte) int {
	// 有人断开时会改动列表，所以要先在锁里复制一份。
	h.mu.RLock()
	list := append([]*Client(nil), h.clients[userID]...)
	h.mu.RUnlock()

	sent := 0
	for _, c := range list {
		select {
		case <-c.Done:
			continue
		default:
		}
		select {
		case c.Send <- data:
			sent++
		default:
			logger.Warnf("[WS] 写缓冲已满，踢掉慢连接: userID=%d", userID)
			c.Conn.Close()
		}
	}
	return sent
}
