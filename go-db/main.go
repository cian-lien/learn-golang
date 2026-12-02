package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	// 匿名导入：只触发 init()，把 "pgx" 驱动注册到标准库 database/sql 中
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	// 1. 准备 DSN（数据库连接串）：协议://用户名:密码@主机:端口/库名?参数
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("请设置 DATABASE_URL 环境变量")
	}

	// 2. 创建连接池句柄（懒加载，此时并不会真的发网络请求连库）
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("sql.Open 失败: %v", err)
	}
	defer db.Close() // 程序退出时优雅关闭池内所有连接

	// 3. 配置连接池 4 个核心参数
	db.SetMaxOpenConns(10)                  // 最多同时打开 10 条连接
	db.SetMaxIdleConns(5)                   // 最多保留 5 条空闲连接复用
	db.SetConnMaxLifetime(30 * time.Minute) // 单条连接最长存活 30 分钟
	db.SetConnMaxIdleTime(5 * time.Minute)  // 空闲超过 5 分钟自动回收

	// 4. 用带超时的 context 主动 Ping，真正建连并校验账号密码
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("连接数据库失败 (PingContext): %v", err)
	}

	// 5. 查看连接池实时状态
	stats := db.Stats()
	fmt.Printf("数据库连接成功！OpenConnections=%d, Idle=%d\n",
		stats.OpenConnections, stats.Idle)

}
