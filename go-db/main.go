package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	// 注意这里需要引入两个包：
	// 1. pgx/v5        -> 提供 pgx.ErrNoRows 等核心定义
	// 2. pgx/v5/pgxpool -> 提供连接池 pgxpool.Pool
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	// 1. 解析连接串并配置连接池参数
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("请设置 DATABASE_URL 环境变量")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("解析配置失败: %v", err)
	}

	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	// 2. 创建连接池（建池本身也要给超时，防止数据库没启动时一直卡死）
	initCtx, initCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer initCancel()

	pool, err := pgxpool.NewWithConfig(initCtx, cfg)
	if err != nil {
		log.Fatalf("创建连接池失败: %v", err)
	}
	defer pool.Close()

	// 3. 验证连通性
	if err := pool.Ping(initCtx); err != nil {
		log.Fatalf("Ping 失败: %v", err)
	}
	fmt.Println("pgxpool 连接成功！")

	// 4. 用 pool.QueryRow 查单条记录（演示正常命中 + 查无记录）
	queryOrderStatus(pool, 1)      // 假设 id=1 存在
	queryOrderStatus(pool, 999999) // 假设 id=999999 不存在，触发 pgx.ErrNoRows

	// 5. 观察连接池状态（可以看到 MinConns 预热出来的空闲连接）
	stat := pool.Stat()
	fmt.Printf("连接池状态 -> 总连接数: %d, 空闲连接: %d, 使用中: %d\n",
		stat.TotalConns(), stat.IdleConns(), stat.AcquiredConns())
}

func queryOrderStatus(pool *pgxpool.Pool, orderID int64) {
	// 每次查询单独派生一个超时 context
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 准备接收结果的变量（注意：如果列可能为 NULL，要用 *string 指针接收）
	var (
		id     int64
		status string
	)

	// QueryRow 不会直接返回 error，错误延迟到调用 .Scan(...) 时返回
	err := pool.QueryRow(
		ctx,
		"SELECT id, status FROM orders WHERE id = $1",
		orderID,
	).Scan(&id, &status) // 必须传指针 &id, &status，且个数与 SELECT 列数一一对应

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			fmt.Printf("订单 id=%d 不存在（命中 pgx.ErrNoRows）\n", orderID)
			return
		}
		fmt.Printf("查询订单 id=%d 失败: %v\n", orderID, err)
		return
	}

	fmt.Printf("查到订单 -> id=%d, status=%s\n", id, status)
}
