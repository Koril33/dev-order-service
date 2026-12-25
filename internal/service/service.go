package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/store"
)

var ErrSeckillQuantityInvalid = errors.New("秒杀商品每人限购1件，数量必须为1")

// Service 业务逻辑层，依赖接口（可测试）
type Service struct {
	Store store.Store
	Cache cache.Cache
}

func New(st store.Store, c cache.Cache) *Service {
	return &Service{Store: st, Cache: c}
}

// ---- settings ----

func (s *Service) SettingTimeout(ctx context.Context, def int) int {
	v, err := s.Store.GetSetting(ctx, "payment_timeout_seconds")
	if err != nil || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func (s *Service) SetSettingTimeout(ctx context.Context, seconds int) error {
	return s.Store.SetSetting(ctx, "payment_timeout_seconds", strconv.Itoa(seconds))
}

// ---- 下单 ----

func (s *Service) CreateOrder(ctx context.Context, userID, productID int64, quantity int) (string, error) {
	p, err := s.Store.GetProduct(ctx, productID)
	if err != nil {
		return "", err
	}

	// 秒杀商品强制数量 1
	if p.IsSeckill && quantity != 1 {
		return "", ErrSeckillQuantityInvalid
	}

	// 秒杀限购（Redis SETNX，永久标记，取消时清除）
	if p.IsSeckill {
		ok, err := s.Cache.MarkSeckillBought(ctx, userID, productID)
		if err != nil {
			return "", fmt.Errorf("seckill mark: %w", err)
		}
		if !ok {
			return "", store.ErrSeckillLimited
		}
	}

	// 确保 Redis 库存键存在（懒加载重建）
	if stock, _ := s.Cache.GetStock(ctx, productID); stock < 0 {
		_ = s.Cache.SetStock(ctx, productID, p.Stock)
	}

	// Redis 预扣库存（防超卖第一道，按数量）
	after, err := s.Cache.DecrStock(ctx, productID, quantity)
	if err != nil {
		_ = s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", fmt.Errorf("decr stock: %w", err)
	}
	if after < 0 {
		_ = s.Cache.IncrStock(ctx, productID, quantity)
		_ = s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", store.ErrStockInsufficient
	}

	orderNo := uuid.NewString()
	timeout := s.SettingTimeout(ctx, 60)
	expiresAt := time.Now().Add(time.Duration(timeout) * time.Second)

	err = s.Store.CreateOrderTx(ctx, store.CreateOrderParams{
		OrderNo:    orderNo,
		UserID:     userID,
		ProductID:  productID,
		Quantity:   quantity,
		TotalPrice: p.Price * quantity,
		IsSeckill:  p.IsSeckill,
		ExpiresAt:  expiresAt,
	})
	if err != nil {
		// PG 失败 → 补偿：回补 Redis 库存 + 清除限购标记
		_ = s.Cache.IncrStock(ctx, productID, quantity)
		_ = s.Cache.ClearSeckillBought(ctx, userID, productID)
		return "", err
	}
	return orderNo, nil
}

// ---- 支付 ----

func (s *Service) PayOrder(ctx context.Context, userID int64, orderNo string) error {
	return s.Store.PayOrderTx(ctx, userID, orderNo)
}

// ---- 取消 ----

func (s *Service) CancelOrder(ctx context.Context, orderNo string) error {
	productID, userID, quantity, err := s.Store.CancelOrderTx(ctx, orderNo)
	if err != nil {
		return err
	}
	if productID == 0 {
		return nil // 已支付或已取消，幂等跳过
	}
	// 事务成功后回补 Redis（缓存对齐，按数量）
	_ = s.Cache.IncrStock(ctx, productID, int(quantity))
	_ = s.Cache.ClearSeckillBought(ctx, userID, productID)
	return nil
}

// ---- 发货 ----

func (s *Service) ShipOrder(ctx context.Context, orderNo string) error {
	return s.Store.ShipOrder(ctx, orderNo)
}
