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
)

// 消息事件类型（发件箱）
const (
	EventOrderCreated  = "order.created"  // 下单 → 延迟消息（超时取消）
	EventOrderPaid     = "order.paid"     // 支付 → 发货消息
	EventOrderCancel   = "order.cancel"   // 超时取消（延迟队列到期）
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Balance      int
	CreatedAt    time.Time
}

type Product struct {
	ID        int64
	Name      string
	Category  string
	Price     int
	Stock     int
	IsSeckill bool
	CreatedAt time.Time
}

type Order struct {
	ID          int64
	OrderNo     string
	UserID      int64
	ProductID   int64
	Quantity    int
	TotalPrice  int
	Status      string
	CreatedAt   time.Time
	PaidAt      *time.Time
	ShippedAt   *time.Time
	CancelledAt *time.Time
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
	`CREATE TABLE IF NOT EXISTS orders (
		id BIGSERIAL PRIMARY KEY,
		order_no TEXT UNIQUE NOT NULL,
		user_id BIGINT NOT NULL REFERENCES users(id),
		product_id BIGINT NOT NULL REFERENCES products(id),
		quantity INT NOT NULL,
		total_price INT NOT NULL,
		status TEXT NOT NULL DEFAULT 'CREATED',
		expires_at TIMESTAMPTZ,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		paid_at TIMESTAMPTZ,
		shipped_at TIMESTAMPTZ,
		cancelled_at TIMESTAMPTZ
	)`,
	`ALTER TABLE orders ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ`,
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
