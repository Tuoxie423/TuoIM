package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ginchat/config"
	"ginchat/initial"
	"ginchat/logger"
	"ginchat/router"
	"ginchat/service"
	"ginchat/ws"

	_ "ginchat/docs" // swagger 文档注册
)

// @title           TuoIM API
// @version         1.0
// @description     即时通讯服务接口文档
// @host            localhost:8080
// @BasePath        /api

func main() {
	config.LoadConfig()
	initial.InitLogger() // 最先初始化日志，后面任何模块都能安全调用 logger
	initial.InitMySQL()
	initial.InitRedis()
	initial.InitSnowflake()

	// 启动消息队列（异步落库 + 推送）
	service.StartMessageQueue()

	// 监听退出信号（Ctrl+C / kill），触发优雅关闭
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// WebSocket 服务（单独端口，与 HTTP 物理隔离）
	wsMux := http.NewServeMux()
	wsMux.HandleFunc("/ws", ws.Connect)
	wsServer := &http.Server{Addr: config.Global.Port.WebSocket, Handler: wsMux}
	go func() {
		if err := wsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[main] WebSocket 服务启动失败: %v", err)
		}
	}()

	// HTTP API 服务
	apiServer := &http.Server{Addr: config.Global.Port.Server, Handler: router.Router()}
	go func() {
		if err := apiServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[main] HTTP 服务启动失败: %v", err)
		}
	}()

	logger.Infof("[main] HTTP 监听 %s，WebSocket 监听 %s", config.Global.Port.Server, config.Global.Port.WebSocket)

	// 阻塞等待退出信号
	<-ctx.Done()
	logger.Infof("[main] 收到退出信号，开始优雅关闭...")
	stop() // 停止捕获信号，之后再次 Ctrl+C 可强制退出

	// ① 先停 HTTP / WebSocket：停止接收新请求，等在途请求完成（各自最多 5s）
	shutdown := func(name string, srv *http.Server) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Errorf("[main] %s 优雅关闭失败: %v", name, err)
		}
	}
	shutdown("HTTP", apiServer)
	shutdown("WebSocket", wsServer)

	// ② 再停消息队列：清空管道，刷掉攒批未落库的消息
	service.StopMessageQueue()

	// ③ 最后：记录退出并关闭日志刷盘
	logger.Infof("[main] 已退出")
	logger.Close()
}
