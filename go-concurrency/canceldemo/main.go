package main

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"
)

func main() {
	fmt.Println("=== 场景 1：WithCancel 主动取消与级联传播 ===")
	demoWithCancel()

	fmt.Println("\n=== 场景 2：WithTimeout 超时自动取消 ===")
	demoWithTimeout()

	fmt.Printf("\n结束时剩余 goroutine 数量: %d\n", runtime.NumGoroutine())
}

// demoWithCancel 演示父 context 取消时，子 context 会自动级联收到 Done 信号
func demoWithCancel() {
	// 1. 从根上下文派生一个可手动取消的父 context
	parentCtx, cancel := context.WithCancel(context.Background())
	// 无论是否提前返回，始终 defer cancel() 防止资源泄漏
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go parentWorker(parentCtx, &wg)

	// 让任务运行 550ms 后主动触发取消
	time.Sleep(550 * time.Millisecond)
	fmt.Println("[main] 发出取消信号...")
	cancel()

	// 等待父子协程都完成清理并退出
	wg.Wait()
	fmt.Println("[main] 所有父子协程已优雅退出")
}

func parentWorker(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()

	// 2. 基于 parentCtx 派生子 context：parentCtx 取消时，childCtx 会自动级联取消
	childCtx, childCancel := context.WithCancel(ctx)
	defer childCancel()

	var childWG sync.WaitGroup
	childWG.Add(1)
	go childWorker(childCtx, &childWG)

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Printf("[parent] 收到退出信号，原因: %v，等待子协程收尾...\n", ctx.Err())
			childWG.Wait()
			fmt.Println("[parent] 清理完成，退出")
			return
		case <-ticker.C:
			fmt.Println("[parent] 正在处理任务...")
		}
	}
}

func childWorker(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()

	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Printf("  [child] 收到级联退出信号，原因: %v，退出\n", ctx.Err())
			return
		case <-ticker.C:
			fmt.Println("  [child] 正在执行子任务...")
		}
	}
}

// demoWithTimeout 演示下游任务耗时超过截止时间时的自动取消与防泄漏写法
func demoWithTimeout() {
	// 设定 350ms 超时
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	// 即使任务提前完成，也必须调用 cancel() 释放底层 timer
	defer cancel()

	// 注意：用容量为 1 的缓冲 channel！
	// 这样即使超时后 main 不再读取，后台协程发送完结果也能立刻退出，不会 goroutine 泄漏
	resultCh := make(chan string, 1)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		res, err := slowRPC(ctx, 800*time.Millisecond)
		if err != nil {
			fmt.Printf("[rpc] 被中止，错误: %v\n", err)
			return
		}
		resultCh <- res
	}()

	select {
	case res := <-resultCh:
		fmt.Printf("[main] 拿到结果: %s\n", res)
	case <-ctx.Done():
		fmt.Printf("[main] 等待超时，放弃请求，原因: %v\n", ctx.Err())
	}

	wg.Wait()
}

// slowRPC 模拟一个支持 context 取消的耗时下游调用
func slowRPC(ctx context.Context, cost time.Duration) (string, error) {
	timer := time.NewTimer(cost)
	defer timer.Stop()

	select {
	case <-timer.C:
		return "RPC 响应成功", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
