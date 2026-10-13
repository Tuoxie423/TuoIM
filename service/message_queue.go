package service

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"ginchat/cache"
	"ginchat/config"
	"ginchat/logger"
	"ginchat/models"
	"ginchat/utils"
	"ginchat/ws"
)

// messageTask 消息任务（消息 + 接收者列表）
type messageTask struct {
	Msg       models.Message
	ToUserIDs []int64 // 接收者列表（单聊 1 人，群聊 N 人）
}

const (
	retryBatchSize = 100 // 死信每轮最多重试多少条
	maxRetry       = 10  // 单条死信最多重试次数，超过移入 dead 队列人工处理
)

var (
	msgCh     = make(chan messageTask, 1024)    // 消息主管道
	persistCh = make(chan models.Message, 1024) // 落库管道
	stopCh    = make(chan struct{})             // 优雅关闭信号（通知 retrier 退出）
	wg        sync.WaitGroup

	// 保护 msgCh 的关闭：发送方持读锁，StopMessageQueue 持写锁关闭，避免向已关闭的 channel 发送导致 panic
	closeMu  sync.RWMutex
	mqClosed bool

	// retryCount 每条死信的重试次数（只在 retrier goroutine 内访问，无需加锁）
	retryCount = make(map[uint64]int)

	errQueueClosed = errors.New("消息队列已关闭")
)

// StartMessageQueue 启动消息队列（main.go 调用）
func StartMessageQueue() {
	wg.Add(3)
	go dispatcher()
	go persister()
	go retrier()
}

// StopMessageQueue 优雅关闭：停止接收新消息，等管道清空
func StopMessageQueue() {
	closeMu.Lock() // 等所有正在投递的请求完成
	mqClosed = true
	close(msgCh) // 停止接收新消息，dispatcher 清空后关闭 persistCh
	closeMu.Unlock()

	close(stopCh) // 通知 retrier 退出
	wg.Wait()
}

// enqueue 投递消息到主管道：满了就阻塞等待（背压，宁可慢不可丢）；队列已关闭时返回错误
func enqueue(task messageTask) error {
	closeMu.RLock()
	defer closeMu.RUnlock()
	if mqClosed {
		return errQueueClosed
	}
	msgCh <- task
	return nil
}

// dispatcher 分发器：推送给接收方 → 丢进落库管道
func dispatcher() {
	defer wg.Done()
	for task := range msgCh {
		msgJSON, _ := json.Marshal(task.Msg)
		for _, uid := range task.ToUserIDs {
			if uid == task.Msg.FromUserID {
				continue // 排除发送者自己
			}
			// 以本机 Hub 的实际连接为准：推到了就算在线，一个连接都没推到才存离线队列
			if ws.DefaultHub.Push(uid, msgJSON) == 0 {
				cache.SaveOfflineMsg(uid, msgJSON)
			}
		}
		persistCh <- task.Msg
	}
	close(persistCh)
}

// persister 落库器：攒批批量落库，失败进死信队列
func persister() {
	defer wg.Done()
	batch := make([]models.Message, 0, 100)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case msg, ok := <-persistCh:
			if !ok {
				flushBatch(batch) // 管道关闭，刷掉剩余
				return
			}
			batch = append(batch, msg)
			if len(batch) >= 100 {
				flushBatch(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 { // 到点没攒满也刷
				flushBatch(batch)
				batch = batch[:0]
			}
		}
	}
}

// flushBatch 批量落库，失败则进死信队列
func flushBatch(batch []models.Message) {
	if len(batch) == 0 {
		return
	}
	if err := config.Global.DB.CreateInBatches(batch, 100).Error; err != nil {
		logger.Errorf("[MQ] 落库失败，进死信队列: err=%v, 条数=%d", err, len(batch))
		for _, msg := range batch {
			msgJSON, _ := json.Marshal(msg)
			cache.SaveFailMsg(msgJSON)
		}
	}
}

// retrier 重试器：定时重试死信队列里的消息，收到停止信号后退出
func retrier() {
	defer wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			retryFailMsg()
		case <-stopCh:
			return
		}
	}
}

// retryFailMsg 拉取一批死信逐条重试：成功删除；失败计数，超过 maxRetry 移入 dead 队列
func retryFailMsg() {
	list := cache.GetFailMsg(retryBatchSize)
	if len(list) == 0 {
		return
	}
	// 数据库不可用时整轮跳过且不计重试次数，避免宕机期间把正常消息都判成"毒消息"
	if sqlDB, err := config.Global.DB.DB(); err != nil || sqlDB.Ping() != nil {
		return
	}

	for _, data := range list {
		var msg models.Message
		if err := json.Unmarshal([]byte(data), &msg); err != nil {
			logger.Errorf("[MQ] 死信消息反序列化失败，移入 dead 队列: err=%v", err)
			cache.MoveFailMsgToDead(data)
			continue
		}

		err := config.Global.DB.Create(&msg).Error
		// 消息 ID 入队前就已生成，主键冲突说明之前其实已落库成功，同样视为成功（重试幂等）
		if err == nil || utils.IsDuplicateKey(err) {
			cache.RemoveFailMsg(data)
			delete(retryCount, msg.ID)
			continue
		}

		retryCount[msg.ID]++
		if retryCount[msg.ID] >= maxRetry {
			logger.Errorf("[MQ] 死信重试 %d 次仍失败，移入 dead 队列: id=%d, err=%v", maxRetry, msg.ID, err)
			cache.MoveFailMsgToDead(data)
			delete(retryCount, msg.ID)
		} else {
			logger.Errorf("[MQ] 死信重试失败: id=%d, 第%d次, err=%v", msg.ID, retryCount[msg.ID], err)
		}
	}
}
