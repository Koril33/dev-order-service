package cache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache 抽象 Redis 操作（供 service 依赖，测试可 mock）
type Cache interface {
	Ping(ctx context.Context) error
	SetStock(ctx context.Context, productID int64, stock int) error
	GetStock(ctx context.Context, productID int64) (int, error)
	DecrStock(ctx context.Context, productID int64, quantity int) (int64, error)
	IncrStock(ctx context.Context, productID int64, quantity int) error
	MarkSeckillBought(ctx context.Context, userID, productID int64) (bool, error)
	ClearSeckillBought(ctx context.Context, userID, productID int64) error
	MarkIdempotent(ctx context.Context, key string) (bool, error)
}

// RedisCache 是 Cache 的真实实现
type RedisCache struct {
	rdb *redis.Client
}

func New(addr, password string) *RedisCache {
	return NewWithDB(addr, password, 0)
}

// NewWithDB 指定 Redis db 编号（测试用 db15 隔离）
func NewWithDB(addr, password string, db int) *RedisCache {
	return &RedisCache{
		rdb: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       db,
		}),
	}
}

func (c *RedisCache) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

func stockKey(productID int64) string {
	return fmt.Sprintf("product_stock:%d", productID)
}

func (c *RedisCache) SetStock(ctx context.Context, productID int64, stock int) error {
	return c.rdb.Set(ctx, stockKey(productID), stock, 0).Err()
}

func (c *RedisCache) GetStock(ctx context.Context, productID int64) (int, error) {
	v, err := c.rdb.Get(ctx, stockKey(productID)).Result()
	if err == redis.Nil {
		return -1, nil
	}
	if err != nil {
		return -1, err
	}
	return strconv.Atoi(v)
}

func (c *RedisCache) DecrStock(ctx context.Context, productID int64, quantity int) (int64, error) {
	return c.rdb.DecrBy(ctx, stockKey(productID), int64(quantity)).Result()
}

func (c *RedisCache) IncrStock(ctx context.Context, productID int64, quantity int) error {
	return c.rdb.IncrBy(ctx, stockKey(productID), int64(quantity)).Err()
}

func seckillKey(userID, productID int64) string {
	return fmt.Sprintf("seckill:user:%d:%d", userID, productID)
}

func (c *RedisCache) MarkSeckillBought(ctx context.Context, userID, productID int64) (bool, error) {
	return c.rdb.SetNX(ctx, seckillKey(userID, productID), "1", 0).Result()
}

func (c *RedisCache) ClearSeckillBought(ctx context.Context, userID, productID int64) error {
	return c.rdb.Del(ctx, seckillKey(userID, productID)).Err()
}

// MarkIdempotent 幂等标记：返回 true 表示首次提交，false 表示重复提交。
func (c *RedisCache) MarkIdempotent(ctx context.Context, key string) (bool, error) {
	return c.rdb.SetNX(ctx, "idempotent:"+key, "1", 10*time.Minute).Result()
}
