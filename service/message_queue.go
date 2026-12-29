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

type messageTask struct {
	Msg       models.Message
	ToUserIDs []int64
}

const (
	retryBatchSize = 100
	maxRetry       = 10
)

var (
	msgCh     = make(chan messageTask, 1024)
	persistCh = make(chan models.Message, 1024)
	stopCh    = make(chan struct{})
	wg        sync.WaitGroup

	// 关队列前要等正在发消息的请求写完。
	closeMu  sync.RWMutex
	mqClosed bool

	retryCount = make(map[uint64]int)

	errQueueClosed = errors.New("消息队列已关闭")
)

func StartMessageQueue() {
	wg.Add(3)
	go dispatcher()
	go persister()
	go retrier()
}

func StopMessageQueue() {
	closeMu.Lock()
	mqClosed = true
	close(msgCh)
	closeMu.Unlock()

	close(stopCh)
	wg.Wait()
}

func enqueue(task messageTask) error {
	closeMu.RLock()
	defer closeMu.RUnlock()
	if mqClosed {
		return errQueueClosed
	}
	msgCh <- task
	return nil
}

func dispatcher() {
	defer wg.Done()
	for task := range msgCh {
		msgJSON, _ := json.Marshal(task.Msg)
		for _, uid := range task.ToUserIDs {
			if uid == task.Msg.FromUserID {
				continue
			}
			// 没有连接能接收这条消息，就留到下次上线再发。
			if ws.DefaultHub.Push(uid, msgJSON) == 0 {
				cache.SaveOfflineMsg(uid, msgJSON)
			}
		}
		persistCh <- task.Msg
	}
	close(persistCh)
}

func persister() {
	defer wg.Done()
	batch := make([]models.Message, 0, 100)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case msg, ok := <-persistCh:
			if !ok {
				flushBatch(batch)
				return
			}
			batch = append(batch, msg)
			if len(batch) >= 100 {
				flushBatch(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				flushBatch(batch)
				batch = batch[:0]
			}
		}
	}
}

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

func retryFailMsg() {
	list := cache.GetFailMsg(retryBatchSize)
	if len(list) == 0 {
		return
	}
	// 数据库连不上时先跳过，别把重试次数用完。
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
		// 消息 ID 已存在，说明之前已经写进数据库了。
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
