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
)

func main() {
	config.LoadConfig()
	initial.InitLogger()
	initial.InitMySQL()
	initial.InitRedis()
	initial.InitSnowflake()

	service.StartMessageQueue()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	wsMux := http.NewServeMux()
	wsMux.HandleFunc("/ws", ws.Connect)
	wsServer := &http.Server{Addr: config.Global.Port.WebSocket, Handler: wsMux}
	go func() {
		if err := wsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[main] WebSocket 服务启动失败: %v", err)
		}
	}()

	apiServer := &http.Server{Addr: config.Global.Port.Server, Handler: router.Router()}
	go func() {
		if err := apiServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[main] HTTP 服务启动失败: %v", err)
		}
	}()

	logger.Infof("[main] HTTP 监听 %s，WebSocket 监听 %s", config.Global.Port.Server, config.Global.Port.WebSocket)

	<-ctx.Done()
	logger.Infof("[main] 收到退出信号，开始优雅关闭...")
	stop()

	// 先停服务，再处理完队列里的消息，最后关日志。
	shutdown := func(name string, srv *http.Server) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Errorf("[main] %s 优雅关闭失败: %v", name, err)
		}
	}
	shutdown("HTTP", apiServer)
	shutdown("WebSocket", wsServer)

	service.StopMessageQueue()

	logger.Infof("[main] 已退出")
	logger.Close()
}
