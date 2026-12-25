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
	ErrStockInsufficient   = errors.New("库存不足")
	ErrOrderNotPayable     = errors.New("订单状态不可支付")
	ErrBalanceInsufficient = errors.New("余额不足")
	ErrOrderNotFound       = errors.New("订单不存在")
	ErrSeckillLimited      = errors.New("秒杀商品每人限购1件")
	ErrOrderExpired        = errors.New("订单已超时")
	ErrProductNotLive      = errors.New("商品未上架")
)

// CreateOrderItem 下单明细（单价在 service 层按当前售价锁定）
type CreateOrderItem struct {
	ProductID int64
	Name      string
	Quantity  int
	Price     int
	IsSeckill bool
}

// CreateOrderParams 下单事务参数
type CreateOrderParams struct {
	OrderNo   string
	UserID    int64
	Items     []CreateOrderItem
	ExpiresAt time.Time
}

// Store 抽象 PG 操作（供 service 依赖，测试可 mock）
type Store interface {
	// 业务（事务）
	GetProduct(ctx context.Context, id int64) (db.Product, error)
	CreateOrderTx(ctx context.Context, p CreateOrderParams) error
	PayOrderTx(ctx context.Context, userID int64, orderNo string) error
	CancelOrderTx(ctx context.Context, orderNo, reason string) ([]db.OrderItem, int64, error)
	ConfirmOrderTx(ctx context.Context, userID int64, orderNo string) error
	ShipOrder(ctx context.Context, orderNo string) error
	GetSetting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error

	// 查询
	ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error)
	ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]OrderRow, int, error)
	GetOrder(ctx context.Context, userID int64, orderNo string) (OrderDetail, error)
	GetUserBalance(ctx context.Context, userID int64) (int, int, error)
	Recharge(ctx context.Context, userID int64, amount int) error

	// 后台
	AdminListProducts(ctx context.Context, page, size int, q, category, status string) ([]db.Product, int, error)
	AdminCreateProduct(ctx context.Context, p AdminProductParams) (int64, error)
	AdminUpdateProduct(ctx context.Context, p AdminProductParams) error
	AdminAdjustStock(ctx context.Context, productID int64, newStock int) error
	AdminListOrders(ctx context.Context, q, status, from string, page, size int) ([]AdminOrderRow, int, error)
	AdminExportOrders(ctx context.Context, q, status, from string) ([]AdminOrderRow, error)
	AdminOverview(ctx context.Context) (AdminStats, error)

	// 认证
	FindUserByUsername(ctx context.Context, username string) (int64, string, error)
	CreateUser(ctx context.Context, username, passwordHash string, balance int) (int64, error)

	// 订单状态（供 htmx 轮询）
	OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error)
}

// AdminProductParams 后台商品创建/更新的参数
type AdminProductParams struct {
	ID            int64
	Name          string
	Category      string
	Description   string
	Price         int
	Stock         int
	IsSeckill     bool
	SeckillPrice  int
	SeckillStartAt *time.Time
	SeckillEndAt  *time.Time
	Status        string
	ImageURL      string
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
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, category, description, price, stock, is_seckill,
		        COALESCE(seckill_price,0), seckill_start_at, seckill_end_at, status, image_url, created_at, updated_at
		 FROM products WHERE id=$1`, id).
		Scan(&p.ID, &p.Name, &p.Category, &p.Description, &p.Price, &p.Stock, &p.IsSeckill,
			&p.SeckillPrice, &p.SeckillStartAt, &p.SeckillEndAt, &p.Status, &p.ImageURL, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return p, ErrOrderNotFound
		}
		return p, err
	}
	return p, nil
}

// CreateOrderTx 事务：校验并扣减每个商品的库存 + 写订单主表 + 写明细 + 写发件箱
func (s *PostgresStore) CreateOrderTx(ctx context.Context, p CreateOrderParams) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	total := 0
	for _, it := range p.Items {
		// 秒杀限购 DB 兜底（Redis SETNX 是并发防护，DB 是真相）
		if it.IsSeckill {
			var cnt int
			if err := tx.QueryRow(ctx,
				`SELECT count(*) FROM orders o JOIN order_items oi ON oi.order_id=o.id
				 WHERE o.user_id=$1 AND oi.product_id=$2 AND o.status IN ('CREATED','PAID','SHIPPED')`,
				p.UserID, it.ProductID).Scan(&cnt); err != nil {
				return err
			}
			if cnt > 0 {
				return ErrSeckillLimited
			}
		}
		ct, err := tx.Exec(ctx,
			"UPDATE products SET stock=stock-$1, updated_at=now() WHERE id=$2 AND stock >= $1",
			it.Quantity, it.ProductID)
		if err != nil || ct.RowsAffected() == 0 {
			return ErrStockInsufficient
		}
		total += it.Price * it.Quantity
	}

	var orderID int64
	// 兼容旧单商品列：product_id/quantity 写首条明细（真相在 order_items）
	firstProductID := int64(0)
	firstQuantity := 0
	if len(p.Items) > 0 {
		firstProductID = p.Items[0].ProductID
		firstQuantity = p.Items[0].Quantity
	}
	if err := tx.QueryRow(ctx,
		"INSERT INTO orders(order_no, user_id, product_id, quantity, total_price, status, expires_at) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id",
		p.OrderNo, p.UserID, firstProductID, firstQuantity, total, db.StatusCreated, p.ExpiresAt).Scan(&orderID); err != nil {
		return err
	}
	for _, it := range p.Items {
		if _, err := tx.Exec(ctx,
			"INSERT INTO order_items(order_id, product_id, product_name, product_price, quantity, line_total) VALUES($1,$2,$3,$4,$5,$6)",
			orderID, it.ProductID, it.Name, it.Price, it.Quantity, it.Price*it.Quantity); err != nil {
			return err
		}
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

// CancelOrderTx 事务：条件更新 CREATED→CANCELLED + 回补库存；返回明细与用户 ID（幂等时返回 nil, 0, nil）
func (s *PostgresStore) CancelOrderTx(ctx context.Context, orderNo, reason string) ([]db.OrderItem, int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	var orderID, userID int64
	err = tx.QueryRow(ctx,
		"UPDATE orders SET status=$1, cancelled_at=now(), cancel_reason=$2 WHERE order_no=$3 AND status=$4 RETURNING id, user_id",
		db.StatusCancelled, reason, orderNo, db.StatusCreated).Scan(&orderID, &userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, nil // 已支付或已取消，幂等跳过
		}
		return nil, 0, err
	}

	rows, err := tx.Query(ctx,
		"SELECT product_id, product_name, product_price, quantity, line_total FROM order_items WHERE order_id=$1", orderID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []db.OrderItem
	for rows.Next() {
		var it db.OrderItem
		if err := rows.Scan(&it.ProductID, &it.ProductName, &it.ProductPrice, &it.Quantity, &it.LineTotal); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}

	for _, it := range items {
		if _, err := tx.Exec(ctx, "UPDATE products SET stock=stock+$1 WHERE id=$2", it.Quantity, it.ProductID); err != nil {
			return nil, 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return items, userID, nil
}

// ConfirmOrderTx 确认收货：SHIPPED→COMPLETED（仅本人，幂等）
func (s *PostgresStore) ConfirmOrderTx(ctx context.Context, userID int64, orderNo string) error {
	ct, err := s.pool.Exec(ctx,
		"UPDATE orders SET status=$1, completed_at=now() WHERE order_no=$2 AND user_id=$3 AND status=$4",
		db.StatusCompleted, orderNo, userID, db.StatusShipped)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrOrderNotFound
	}
	return nil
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
