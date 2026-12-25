package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// 订单状态
const (
	StatusCreated   = "CREATED"   // 待支付
	StatusPaid      = "PAID"      // 已支付
	StatusShipped   = "SHIPPED"   // 已发货
	StatusCancelled = "CANCELLED" // 已取消
	StatusCompleted = "COMPLETED" // 已完成（确认收货）
)

// 商品状态
const (
	ProductLive    = "live"    // 上架销售
	ProductDraft   = "draft"   // 草稿（不可购买）
	ProductOffline = "offline" // 下架（不可购买）
)

// 取消来源
const (
	CancelSourceUser    = "user"    // 用户主动取消
	CancelSourceTimeout = "timeout" // 支付超时取消
)

// 消息事件类型（发件箱）
const (
	EventOrderCreated = "order.created" // 下单 → 延迟消息（超时取消）
	EventOrderPaid    = "order.paid"    // 支付 → 发货消息
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Balance      int
	CreatedAt    time.Time
}

// Product 商品（含秒杀活动与上下架状态）
type Product struct {
	ID             int64
	Name           string
	Category       string
	Description    string
	Price          int // 日常售价
	Stock          int
	IsSeckill      bool
	SeckillPrice   int // 活动价（0 表示未设置）
	SeckillStartAt *time.Time
	SeckillEndAt   *time.Time
	Status         string // live/draft/offline
	ImageURL       string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CurrentPrice 返回"当前生效售价"：秒杀活动进行中且设置了活动价则取活动价，否则取日常价。
// 未设置活动时间窗口的秒杀商品视为持续进行（兼容旧数据）。
func (p Product) CurrentPrice(now time.Time) int {
	if p.SeckillActive(now) && p.SeckillPrice > 0 {
		return p.SeckillPrice
	}
	return p.Price
}

// SeckillActive 秒杀活动当前是否进行中（决定限购与活动价是否生效）。
// 未设置时间窗口的秒杀商品视为持续进行。
func (p Product) SeckillActive(now time.Time) bool {
	if !p.IsSeckill {
		return false
	}
	if p.SeckillStartAt == nil && p.SeckillEndAt == nil {
		return true
	}
	if p.SeckillStartAt != nil && p.SeckillEndAt != nil {
		return !now.Before(*p.SeckillStartAt) && now.Before(*p.SeckillEndAt)
	}
	return false
}

// Order 订单主表（total_price 为整单金额；明细见 OrderItem）
type Order struct {
	ID           int64
	OrderNo      string
	UserID       int64
	TotalPrice   int
	Status       string
	CreatedAt    time.Time
	PaidAt       *time.Time
	ShippedAt    *time.Time
	CancelledAt  *time.Time
	CompletedAt  *time.Time
	CancelReason string
}

// OrderItem 订单明细（商品快照）
type OrderItem struct {
	ProductID    int64  `json:"product_id"`
	ProductName  string `json:"product_name"`
	ProductPrice int    `json:"product_price"`
	Quantity     int    `json:"quantity"`
	LineTotal    int    `json:"line_total"`
}

type Outbox struct {
	ID        int64
	EventType string
	Payload   string
	Status    string
	CreatedAt time.Time
}

var migrationSQL = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id BIGSERIAL PRIMARY KEY,
		username TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		balance INT NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	`CREATE TABLE IF NOT EXISTS products (
		id BIGSERIAL PRIMARY KEY,
		name TEXT NOT NULL,
		category TEXT NOT NULL,
		price INT NOT NULL,
		stock INT NOT NULL DEFAULT 0,
		is_seckill BOOLEAN NOT NULL DEFAULT false,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	// 商品扩展字段（增量迁移，兼容旧库）
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS seckill_price INT`,
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS seckill_start_at TIMESTAMPTZ`,
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS seckill_end_at TIMESTAMPTZ`,
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'live'`,
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS image_url TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE products ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`,
	`CREATE TABLE IF NOT EXISTS orders (
		id BIGSERIAL PRIMARY KEY,
		order_no TEXT UNIQUE NOT NULL,
		user_id BIGINT NOT NULL REFERENCES users(id),
		product_id BIGINT NOT NULL DEFAULT 0 REFERENCES products(id),
		quantity INT NOT NULL DEFAULT 0,
		total_price INT NOT NULL,
		status TEXT NOT NULL DEFAULT 'CREATED',
		expires_at TIMESTAMPTZ,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		paid_at TIMESTAMPTZ,
		shipped_at TIMESTAMPTZ,
		cancelled_at TIMESTAMPTZ
	)`,
	`ALTER TABLE orders ADD COLUMN IF NOT EXISTS product_id BIGINT NOT NULL DEFAULT 0`,
	`ALTER TABLE orders ADD COLUMN IF NOT EXISTS quantity INT NOT NULL DEFAULT 0`,
	`ALTER TABLE orders ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ`,
	`ALTER TABLE orders ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ`,
	`ALTER TABLE orders ADD COLUMN IF NOT EXISTS cancel_reason TEXT`,
	// 订单明细表（多商品订单）
	`CREATE TABLE IF NOT EXISTS order_items (
		id BIGSERIAL PRIMARY KEY,
		order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
		product_id BIGINT NOT NULL REFERENCES products(id),
		product_name TEXT NOT NULL,
		product_price INT NOT NULL,
		quantity INT NOT NULL,
		line_total INT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS outbox (
		id BIGSERIAL PRIMARY KEY,
		event_type TEXT NOT NULL,
		payload TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		created_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox(status)`,
	`CREATE INDEX IF NOT EXISTS idx_orders_user ON orders(user_id)`,
	`CREATE INDEX IF NOT EXISTS idx_order_items_order ON order_items(order_id)`,
	`CREATE INDEX IF NOT EXISTS idx_products_category ON products(category)`,
}

// Connect 建立 PG 连接池并执行迁移
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("pg ping: %w", err)
	}
	for _, sql := range migrationSQL {
		if _, err := pool.Exec(ctx, sql); err != nil {
			return nil, fmt.Errorf("migration: %w", err)
		}
	}
	return pool, nil
}
