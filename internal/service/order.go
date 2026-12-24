package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/outbox"
)

var (
	ErrStockInsufficient = errors.New("库存不足")
	ErrSeckillLimited    = errors.New("秒杀商品每人限购1件")
	ErrOrderNotPayable   = errors.New("订单状态不可支付")
	ErrBalanceInsufficient = errors.New("余额不足")
	ErrOrderNotFound     = errors.New("订单不存在")
)

type Service struct {
	Pool  *pgxpool.Pool
	Cache *cache.Cache
}

// SettingTimeout 读取支付超时时间（秒），不存在用默认值
func (s *Service) SettingTimeout(ctx context.Context, def int) int {
	var v string
	err := s.Pool.QueryRow(ctx, "SELECT value FROM settings WHERE key='payment_timeout_seconds'").Scan(&v)
	if err != nil || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// SetSettingTimeout 后台修改支付超时时间
func (s *Service) SetSettingTimeout(ctx context.Context, seconds int) error {
	_, err := s.Pool.Exec(ctx,
		"INSERT INTO settings(key, value) VALUES('payment_timeout_seconds', $1) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value",
		strconv.Itoa(seconds))
	return err
}

// CreateOrder 下单：Redis 预扣库存 → PG 扣库存+写订单+写发件箱（同事务）→ 失败补偿
func (s *Service) CreateOrder(ctx context.Context, userID, productID int64, quantity int) (string, error) {
	var p db.Product
	err := s.Pool.QueryRow(ctx, "SELECT id, name, category, price, stock, is_seckill FROM products WHERE id=$1", productID).
		Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.IsSeckill)
	if err != nil {
		return "", ErrOrderNotFound
	}

	// 秒杀限购（Redis SETNX）
	if p.IsSeckill {
		ok, err := s.Cache.MarkSeckillBought(ctx, userID, productID, 24*time.Hour)
		if err != nil {
			return "", fmt.Errorf("seckill mark: %w", err)
		}
		if !ok {
			return "", ErrSeckillLimited
		}
	}

	// 确保 Redis 库存键存在（懒加载重建，Redis 重启后缓存丢失时从 PG 回填）
	if stock, _ := s.Cache.GetStock(ctx, productID); stock < 0 {
		_ = s.Cache.SetStock(ctx, productID, p.Stock)
	}

	// Redis 预扣库存（防超卖第一道）
	after, err := s.Cache.DecrStock(ctx, productID)
	if err != nil {
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", fmt.Errorf("decr stock: %w", err)
	}
	if after < 0 {
		_ = s.Cache.IncrStock(ctx, productID)
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", ErrStockInsufficient
	}

	orderNo := uuid.NewString()
	timeout := s.SettingTimeout(ctx, 60)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		_ = s.Cache.IncrStock(ctx, productID)
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", err
	}
	defer tx.Rollback(ctx)

	// PG 扣库存（最终防超卖兜底）
	ct, err := tx.Exec(ctx, "UPDATE products SET stock=stock-$1 WHERE id=$2 AND stock >= $1", quantity, productID)
	if err != nil || ct.RowsAffected() == 0 {
		_ = s.Cache.IncrStock(ctx, productID)
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", ErrStockInsufficient
	}

	// 写订单
	_, err = tx.Exec(ctx,
		"INSERT INTO orders(order_no, user_id, product_id, quantity, total_price, status) VALUES($1,$2,$3,$4,$5,$6)",
		orderNo, userID, productID, quantity, p.Price*quantity, db.StatusCreated)
	if err != nil {
		_ = s.Cache.IncrStock(ctx, productID)
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", err
	}

	// 写发件箱（同事务，保证订单+消息原子）
	if err := outbox.Add(ctx, tx, db.EventOrderCreated, outbox.Message{OrderNo: orderNo, TimeoutSeconds: timeout}); err != nil {
		_ = s.Cache.IncrStock(ctx, productID)
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		_ = s.Cache.IncrStock(ctx, productID)
		s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", err
	}
	return orderNo, nil
}

// PayOrder 支付：条件更新 CREATED→PAID + 扣余额 + 写发件箱（同事务）
func (s *Service) PayOrder(ctx context.Context, userID int64, orderNo string) error {
	var total int
	err := s.Pool.QueryRow(ctx, "SELECT total_price FROM orders WHERE order_no=$1 AND user_id=$2", orderNo, userID).Scan(&total)
	if err != nil {
		return ErrOrderNotFound
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, "UPDATE orders SET status=$1, paid_at=now() WHERE order_no=$2 AND status=$3",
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

// CancelOrder 超时取消：条件更新 CREATED→CANCELLED + 回补库存（同事务，幂等）
func (s *Service) CancelOrder(ctx context.Context, orderNo string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var productID, userID, quantity int64
	err = tx.QueryRow(ctx,
		"UPDATE orders SET status=$1, cancelled_at=now() WHERE order_no=$2 AND status=$3 RETURNING product_id, user_id, quantity",
		db.StatusCancelled, orderNo, db.StatusCreated).Scan(&productID, &userID, &quantity)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // 已支付或已取消，幂等跳过
		}
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE products SET stock=stock+$1 WHERE id=$2", quantity, productID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// 事务成功后回补 Redis（缓存对齐，极端不一致靠对账兜底）
	_ = s.Cache.IncrStock(ctx, productID)
	_ = s.Cache.ClearSeckillBought(ctx, userID, productID)
	return nil
}

// ShipOrder 发货：条件更新 PAID → SHIPPED（幂等）
func (s *Service) ShipOrder(ctx context.Context, orderNo string) error {
	_, err := s.Pool.Exec(ctx,
		"UPDATE orders SET status=$1, shipped_at=now() WHERE order_no=$2 AND status=$3",
		db.StatusShipped, orderNo, db.StatusPaid)
	return err
}
