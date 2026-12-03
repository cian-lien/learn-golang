package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	// 1. 初始化 Redis 客户端（并发安全的连接池句柄）
	rdb := redis.NewClient(&redis.Options{
		Addr:         "localhost:6379",
		PoolSize:     20,
		MinIdleConns: 5,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	})
	defer rdb.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 2. 验证连通性
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Redis 连接失败: %v", err)
	}
	fmt.Println("Redis 连接成功！")

	// 3. 写入带 30 秒 TTL 的 Key，并演示命中 vs redis.Nil 未命中
	if err := rdb.Set(ctx, "demo:user:1", "Alice", 30*time.Second).Err(); err != nil {
		log.Fatalf("Set 失败: %v", err)
	}
	checkKey(ctx, rdb, "demo:user:1")    // 存在
	checkKey(ctx, rdb, "demo:user:9999") // 不存在 -> 命中 redis.Nil

	// 4. 对比实验：普通循环写 100 个 Key vs Pipelined 批量写 100 个 Key
	const count = 100
	costNormal := benchmarkNormalSet(ctx, rdb, count)
	costPipe := benchmarkPipelineSet(ctx, rdb, count)

	fmt.Printf("\n=== 写入 %d 个 Key 耗时对比 ===\n", count)
	fmt.Printf("普通循环 rdb.Set: %v\n", costNormal)
	fmt.Printf("Pipeline 批量写入: %v\n", costPipe)
}

func checkKey(ctx context.Context, rdb *redis.Client, key string) {
	val, err := rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		fmt.Printf("[Get] %s -> 缓存未命中 (redis.Nil)\n", key)
		return
	}
	if err != nil {
		fmt.Printf("[Get] %s -> Redis 异常: %v\n", key, err)
		return
	}
	fmt.Printf("[Get] %s -> 命中缓存: %s\n", key, val)
}

// 方式 A：普通循环逐条发，产生 100 次网络往返（RTT）
func benchmarkNormalSet(ctx context.Context, rdb *redis.Client, count int) time.Duration {
	start := time.Now()
	for i := 0; i < count; i++ {
		key := fmt.Sprintf("demo:normal:%d", i)
		if err := rdb.Set(ctx, key, i, 1*time.Minute).Err(); err != nil {
			log.Fatalf("普通 Set 失败: %v", err)
		}
	}
	return time.Since(start)
}

// 方式 B：Pipeline 打包一次性发送，只产生 1 次网络往返（RTT）
func benchmarkPipelineSet(ctx context.Context, rdb *redis.Client, count int) time.Duration {
	start := time.Now()

	// 注意：回调函数内部只负责“往缓冲区排队”，并不会立刻发请求！
	// 等回调函数 return nil 后，go-redis 会自动调用 pipe.Exec(ctx) 一次性发出全部命令。
	_, err := rdb.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for i := 0; i < count; i++ {
			key := fmt.Sprintf("demo:pipe:%d", i)
			// 这里用的是 pipe.Set，不是 rdb.Set！
			pipe.Set(ctx, key, i, 1*time.Minute)
		}
		return nil
	})
	if err != nil {
		log.Fatalf("Pipeline 执行失败: %v", err)
	}

	return time.Since(start)
}
