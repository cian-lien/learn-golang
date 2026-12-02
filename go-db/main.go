package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Order 字段通过 db:"..." tag 与 SQL 返回的列名绑定
type Order struct {
	ID     int64  `db:"id"`
	Status string `db:"status"`
}

func main() {
	dsn := "postgres://postgres:your_password@localhost:5432/postgres?sslmode=disable"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("创建连接池失败: %v", err)
	}
	defer pool.Close()

	// 实验 1：正常用 RowToStructByName 扫描多行到 []Order
	listOrdersStrict(pool, 5)

	// 实验 2：SQL 多查了一列 extra_col，对比严格模式 vs Lax 宽松模式
	compareStrictAndLax(pool)
}

func listOrdersStrict(pool *pgxpool.Pool, limit int) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 注意：即使把 status 写在 id 前面，RowToStructByName 也能按列名准确映射
	rows, err := pool.Query(ctx, "SELECT status, id FROM orders ORDER BY id LIMIT $1", limit)
	if err != nil {
		fmt.Printf("[实验1] 查询失败: %v\n", err)
		return
	}

	// CollectRows 内部会自动遍历、自动 rows.Close()、自动检查 rows.Err()
	orders, err := pgx.CollectRows(rows, pgx.RowToStructByName[Order])
	if err != nil {
		fmt.Printf("[实验1] 扫描失败: %v\n", err)
		return
	}

	fmt.Printf("[实验1] 成功扫出 %d 条订单:\n", len(orders))
	for _, o := range orders {
		fmt.Printf("  %+v\n", o)
	}
}

func compareStrictAndLax(pool *pgxpool.Pool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	sqlWithExtra := "SELECT id, status, 1 AS extra_col FROM orders ORDER BY id LIMIT 2"

	// 2A：严格模式（RowToStructByName）遇到结构体里没有的列会报错
	rows1, err := pool.Query(ctx, sqlWithExtra)
	if err != nil {
		fmt.Printf("[实验2A] 查询失败: %v\n", err)
		return
	}
	_, err = pgx.CollectRows(rows1, pgx.RowToStructByName[Order])
	fmt.Printf("[实验2A - 严格模式] 预期报错: %v\n", err)

	// 2B：宽松模式（RowToStructByNameLax）会自动忽略结构体里不存在的多余列
	rows2, err := pool.Query(ctx, sqlWithExtra)
	if err != nil {
		fmt.Printf("[实验2B] 查询失败: %v\n", err)
		return
	}
	orders, err := pgx.CollectRows(rows2, pgx.RowToStructByNameLax[Order])
	if err != nil {
		fmt.Printf("[实验2B] 扫描失败: %v\n", err)
		return
	}
	fmt.Printf("[实验2B - 宽松模式] 忽略多余列并成功扫出 %d 条: %+v\n", len(orders), orders)
}
