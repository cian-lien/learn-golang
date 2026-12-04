package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// Lua 脚本：原子执行“比对 token -> 一致才删除”
// KEYS[1] 对应传入的锁 Key，ARGV[1] 对应传入的当前持有者 token
var unlockScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("DEL", KEYS[1])
else
    return 0
end
`)

// newToken 用标准库 crypto/rand 生成 32 位随机十六进制字符串，作为本次加锁的唯一身份凭证
func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("生成随机 token 失败: %v", err)
	}
	return hex.EncodeToString(b)
}

// TryLock 原子加锁（底层命令：SET key token NX EX ttl）
func TryLock(ctx context.Context, rdb *redis.Client, key, token string, ttl time.Duration) (bool, error) {
	return rdb.SetNX(ctx, key, token, ttl).Result()
}

// Unlock 原子释放锁（只有 token 匹配才允许删除，防止误删别人的锁）
func Unlock(ctx context.Context, rdb *redis.Client, key, token string) (bool, error) {
	res, err := unlockScript.Run(ctx, rdb, []string{key}, token).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

func main() {
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	defer rdb.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	lockKey := "lock:order:create:1001"
	// 先清理可能残留的旧测试锁
	rdb.Del(ctx, lockKey)

	tokenA := newToken()
	tokenB := newToken()

	// 1. 节点 A 尝试加锁（10 秒自动过期）-> 预期成功 (true)
	ok, err := TryLock(ctx, rdb, lockKey, tokenA, 10*time.Second)
	if err != nil {
		log.Fatalf("节点 A 加锁出错: %v", err)
	}
	fmt.Printf("1. 节点 A 加锁结果: %v (token=%s...)\n", ok, tokenA[:8])

	// 2. 节点 B 趁 A 没释放时尝试抢同一把锁 -> 预期失败 (false)
	ok, err = TryLock(ctx, rdb, lockKey, tokenB, 10*time.Second)
	if err != nil {
		log.Fatalf("节点 B 加锁出错: %v", err)
	}
	fmt.Printf("2. 节点 B 抢锁结果: %v (被 A 互斥挡住)\n", ok)

	// 3. 核心验证：节点 B 用自己的错误 tokenB 尝试释放 A 的锁 -> Lua 拒绝删除，预期返回 false！
	released, err := Unlock(ctx, rdb, lockKey, tokenB)
	if err != nil {
		log.Fatalf("节点 B 释放锁出错: %v", err)
	}
	fmt.Printf("3. 节点 B 用错误 token 尝试删锁: %v (成功防住误删！)\n", released)

	// 4. 节点 A 用自己正确的 tokenA 释放锁 -> 预期返回 true
	released, err = Unlock(ctx, rdb, lockKey, tokenA)
	if err != nil {
		log.Fatalf("节点 A 释放锁出错: %v", err)
	}
	fmt.Printf("4. 节点 A 用正确 token 释放锁: %v\n", released)

	// 5. A 释放后，节点 B 再次尝试加锁 -> 预期成功 (true)
	ok, err = TryLock(ctx, rdb, lockKey, tokenB, 10*time.Second)
	if err != nil {
		log.Fatalf("节点 B 再次加锁出错: %v", err)
	}
	fmt.Printf("5. A 释放后，节点 B 再次抢锁: %v\n", ok)

	// 收尾释放 B 的锁
	Unlock(ctx, rdb, lockKey, tokenB)
}
