package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func slowHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Println("收到慢请求，开始处理...")
	time.Sleep(3 * time.Second)
	_, _ = w.Write([]byte("慢请求处理完成！\n"))
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/slow", slowHandler)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-quit

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			fmt.Printf("优雅停机失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Println("优雅退出完成！")
	}()
	fmt.Println("服务启动，监听 :8080")
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		fmt.Printf("服务启动异常: %v\n", err)
		os.Exit(1)
	}
}
