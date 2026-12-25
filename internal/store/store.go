package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/outbox"
)

// 业务错误（PG 层产生）
var (
	ErrStockInsufficient  = errors.New("库存不足")
	ErrOrderNotPayable    = errors.New("订单状态不可支付")
	ErrBalanceInsufficient = errors.New("余额不足")
	ErrOrderNotFound      = errors.New("订单不存在")
	ErrSeckillLimited     = errors.New("秒杀商品每人限购1件")
	ErrOrderExpired       = errors.New("订单已超时")
)

// CreateOrderParams 下单事务参数
type CreateOrderParams struct {
	OrderNo    string
	UserID     int64
	ProductID  int64
	Quantity   int
	TotalPrice int
	IsSeckill  bool
	ExpiresAt  time.Time
}

// Store 抽象 PG 操作（供 service 依赖，测试可 mock）
type Store interface {
	// 业务（事务）
	GetProduct(ctx context.Context, id int64) (db.Product, error)
	CreateOrderTx(ctx context.Context, p CreateOrderParams) error
	PayOrderTx(ctx context.Context, userID int64, orderNo string) error
	CancelOrderTx(ctx context.Context, orderNo string) (productID, userID, quantity int64, err error)
	ShipOrder(ctx context.Context, orderNo string) error
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error

	// 查询
	ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error)
	ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]OrderRow, int, error)
	GetOrder(ctx context.Context, userID int64, orderNo string) (OrderDetail, error)
	GetUserBalance(ctx context.Context, userID int64) (int, int, error)
	Recharge(ctx context.Context, userID int64, amount int) error
	AdminListProducts(ctx context.Context, page, size int) ([]db.Product, int, error)
	AdminCreateProduct(ctx context.Context, name, category string, price, stock int, isSeckill bool) (int64, error)

	// 认证
	FindUserByUsername(ctx context.Context, username string) (int64, string, error)
	CreateUser(ctx context.Context, username, passwordHash string, balance int) (int64, error)

	// 订单状态（供 htmx 轮询）
	OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error)
}

// PostgresStore 是 Store 的真实实现
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) GetProduct(ctx context.Context, id int64) (db.Product, error) {
	var p db.Product
	err := s.pool.QueryRow(ctx, "SELECT id, name, category, price, stock, is_seckill FROM products WHERE id=$1", id).
		Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.IsSeckill)
	if err != nil {
		return p, ErrOrderNotFound
	}
	return p, nil
}

// CreateOrderTx 事务：扣库存 + 写订单 + 写发件箱
func (s *PostgresStore) CreateOrderTx(ctx context.Context, p CreateOrderParams) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 秒杀限购 DB 兜底（Redis SETNX 是并发防护，DB 是真相）
	if p.IsSeckill {
		var cnt int
		if err := tx.QueryRow(ctx,
			"SELECT count(*) FROM orders WHERE user_id=$1 AND product_id=$2 AND status IN ('CREATED','PAID','SHIPPED')",
			p.UserID, p.ProductID).Scan(&cnt); err != nil {
			return err
		}
		if cnt > 0 {
			return ErrSeckillLimited
		}
	}

	ct, err := tx.Exec(ctx, "UPDATE products SET stock=stock-$1 WHERE id=$2 AND stock >= $1", p.Quantity, p.ProductID)
	if err != nil || ct.RowsAffected() == 0 {
		return ErrStockInsufficient
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO orders(order_no, user_id, product_id, quantity, total_price, status, expires_at) VALUES($1,$2,$3,$4,$5,$6,$7)",
		p.OrderNo, p.UserID, p.ProductID, p.Quantity, p.TotalPrice, db.StatusCreated, p.ExpiresAt); err != nil {
		return err
	}
	if err := outbox.Add(ctx, tx, db.EventOrderCreated, outbox.Message{OrderNo: p.OrderNo, ExpiresAt: p.ExpiresAt}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PayOrderTx 事务：条件更新 CREATED→PAID + 扣余额 + 写发件箱
func (s *PostgresStore) PayOrderTx(ctx context.Context, userID int64, orderNo string) error {
	var total int
	var status string
	var expiresAt *time.Time
	err := s.pool.QueryRow(ctx,
		"SELECT total_price, status, expires_at FROM orders WHERE order_no=$1 AND user_id=$2", orderNo, userID).
		Scan(&total, &status, &expiresAt)
	if err != nil {
		return ErrOrderNotFound
	}
	if status != db.StatusCreated {
		return ErrOrderNotPayable
	}
	if expiresAt != nil && time.Now().After(*expiresAt) {
		return ErrOrderExpired
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, "UPDATE orders SET status=$1, paid_at=now() WHERE order_no=$2 AND status=$3 AND (expires_at IS NULL OR expires_at > now())",
		db.StatusPaid, orderNo, db.StatusCreated)
	if err != nil || ct.RowsAffected() == 0 {
		return ErrOrderNotPayable
	}
	ct, err = tx.Exec(ctx, "UPDATE users SET balance=balance-$1 WHERE id=$2 AND balance >= $1", total, userID)
	if err != nil || ct.RowsAffected() == 0 {
		return ErrBalanceInsufficient
	}
	if err := outbox.Add(ctx, tx, db.EventOrderPaid, outbox.Message{OrderNo: orderNo}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CancelOrderTx 事务：条件更新 CREATED→CANCELLED + 回补库存；返回回补所需信息（幂等时返回 0 值）
func (s *PostgresStore) CancelOrderTx(ctx context.Context, orderNo string) (int64, int64, int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback(ctx)

	var productID, userID, quantity int64
	err = tx.QueryRow(ctx,
		"UPDATE orders SET status=$1, cancelled_at=now() WHERE order_no=$2 AND status=$3 RETURNING product_id, user_id, quantity",
		db.StatusCancelled, orderNo, db.StatusCreated).Scan(&productID, &userID, &quantity)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, 0, nil // 已支付或已取消，幂等跳过
		}
		return 0, 0, 0, err
	}
	if _, err := tx.Exec(ctx, "UPDATE products SET stock=stock+$1 WHERE id=$2", quantity, productID); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, 0, err
	}
	return productID, userID, quantity, nil
}

func (s *PostgresStore) ShipOrder(ctx context.Context, orderNo string) error {
	_, err := s.pool.Exec(ctx,
		"UPDATE orders SET status=$1, shipped_at=now() WHERE order_no=$2 AND status=$3",
		db.StatusShipped, orderNo, db.StatusPaid)
	return err
}

func (s *PostgresStore) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.pool.QueryRow(ctx, "SELECT value FROM settings WHERE key=$1", key).Scan(&v)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return v, nil
}

func (s *PostgresStore) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.pool.Exec(ctx,
		"INSERT INTO settings(key, value) VALUES($1, $2) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value",
		key, value)
	return err
}
