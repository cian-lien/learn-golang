package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Product struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Stock int    `json:"stock"`
}

type ProductRepo struct {
	pool *pgxpool.Pool
	rdb  *redis.Client
}

func productCacheKey(id int) string {
	return fmt.Sprintf("product:detail:%d", id)
}

// GetProduct：Cache-Aside 标准读路径（含 Redis 异常降级）
func (r *ProductRepo) GetProduct(ctx context.Context, id int) (*Product, error) {
	key := productCacheKey(id)

	// 1. 先查 Redis
	raw, err := r.rdb.Get(ctx, key).Result()
	if err == nil {
		var p Product
		if uErr := json.Unmarshal([]byte(raw), &p); uErr == nil {
			fmt.Printf("[读路径] 命中 Redis 缓存: %+v\n", p)
			return &p, nil
		}
		// 如果缓存里的 JSON 损坏，不阻断，继续回源查库覆盖
	} else if !errors.Is(err, redis.Nil) {
		// 关键工程细节：Redis 超时或宕机时打告警日志，降级回源查库，不让缓存故障拖垮业务
		log.Printf("[告警] Redis 读取异常，降级查 PostgreSQL: %v", err)
	}

	// 2. 缓存未命中（redis.Nil）或降级 -> 回源查 PostgreSQL
	var p Product
	err = r.pool.QueryRow(ctx,
		"SELECT id, name, stock FROM products WHERE id = $1", id,
	).Scan(&p.ID, &p.Name, &p.Stock)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("商品 %d 不存在", id)
		}
		return nil, err
	}
	fmt.Printf("[读路径] 缓存未命中 -> 回源 PostgreSQL 查到: %+v\n", p)

	// 3. 回填 Redis（务必带合理 TTL；回填失败只打日志，不影响主流程返回）
	if data, mErr := json.Marshal(p); mErr == nil {
		if sErr := r.rdb.Set(ctx, key, data, 5*time.Minute).Err(); sErr != nil {
			log.Printf("[告警] 回填 Redis 失败: %v", sErr)
		}
	}

	return &p, nil
}

// UpdateProductStock：Cache-Aside 标准写路径（先更新库，再删缓存 + 失败重试）
func (r *ProductRepo) UpdateProductStock(ctx context.Context, id, newStock int) error {
	// 1. 先更新 PostgreSQL
	tag, err := r.pool.Exec(ctx,
		"UPDATE products SET stock = $1 WHERE id = $2", newStock, id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("商品 %d 不存在", id)
	}
	fmt.Printf("[写路径] PostgreSQL 更新成功: id=%d, newStock=%d\n", id, newStock)

	// 2. 再删除 Redis 缓存（带简单重试兜底，防止偶发网络抖动遗留脏缓存）
	key := productCacheKey(id)
	var delErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if delErr = r.rdb.Del(ctx, key).Err(); delErr == nil {
			fmt.Printf("[写路径] 已删除 Redis 缓存: %s\n", key)
			return nil
		}
		time.Sleep(time.Duration(attempt*50) * time.Millisecond)
	}

	// 极端情况 3 次都删失败：记 Error 告警（生产可发异步消息队列补偿），最终还有 TTL 兜底
	log.Printf("[严重告警] 删除缓存 %s 连续失败，依赖补偿/TTL 兜底: %v", key, delErr)
	return nil
}

func main() {
	pgDSN := "postgres://postgres:your_password@localhost:5432/postgres?sslmode=disable"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, pgDSN)
	if err != nil {
		log.Fatalf("PG 连接失败: %v", err)
	}
	defer pool.Close()

	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	defer rdb.Close()

	repo := &ProductRepo{pool: pool, rdb: rdb}

	// 先清掉旧缓存，保证实验从干净状态开始
	rdb.Del(ctx, productCacheKey(1))

	// 第 1 次读：缓存未命中 -> 查 PG -> 回填 Redis
	repo.GetProduct(ctx, 1)

	// 第 2 次读：直接命中 Redis（不查 PG）
	repo.GetProduct(ctx, 1)

	// 写操作：先改 PG 库存为 88 -> 再删 Redis 缓存
	if err := repo.UpdateProductStock(ctx, 1, 88); err != nil {
		log.Fatalf("更新失败: %v", err)
	}

	// 第 3 次读：缓存已被删 -> 回源 PG 拿到最新 stock=88 -> 重新回填 Redis
	repo.GetProduct(ctx, 1)
}
