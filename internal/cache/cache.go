package cache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	rdb *redis.Client
}

func New(addr, password string) *Cache {
	return &Cache{
		rdb: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
			DB:       0,
		}),
	}
}

func (c *Cache) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

func stockKey(productID int64) string {
	return fmt.Sprintf("product_stock:%d", productID)
}

// SetStock 预热/校准库存
func (c *Cache) SetStock(ctx context.Context, productID int64, stock int) error {
	return c.rdb.Set(ctx, stockKey(productID), stock, 0).Err()
}

// GetStock 读库存（不存在返回 -1）
func (c *Cache) GetStock(ctx context.Context, productID int64) (int, error) {
	v, err := c.rdb.Get(ctx, stockKey(productID)).Result()
	if err == redis.Nil {
		return -1, nil
	}
	if err != nil {
		return -1, err
	}
	return strconv.Atoi(v)
}

// DecrStock 原子扣库存，返回扣减后的值；调用方判断 <0 表示库存不足
func (c *Cache) DecrStock(ctx context.Context, productID int64) (int64, error) {
	return c.rdb.Decr(ctx, stockKey(productID)).Result()
}

// IncrStock 回补库存
func (c *Cache) IncrStock(ctx context.Context, productID int64) error {
	return c.rdb.Incr(ctx, stockKey(productID)).Err()
}

// 秒杀限购标记：seckill:user:{userID}:{productID}，值为 1 表示已买过
func seckillKey(userID, productID int64) string {
	return fmt.Sprintf("seckill:user:%d:%d", userID, productID)
}

// MarkSeckillBought 标记用户已购秒杀商品（带过期，SETNX 保证幂等）
func (c *Cache) MarkSeckillBought(ctx context.Context, userID, productID int64, ttl time.Duration) (bool, error) {
	return c.rdb.SetNX(ctx, seckillKey(userID, productID), "1", ttl).Result()
}

// ClearSeckillBought 取消时清除限购标记（回补后可再买）
func (c *Cache) ClearSeckillBought(ctx context.Context, userID, productID int64) error {
	return c.rdb.Del(ctx, seckillKey(userID, productID)).Err()
}
