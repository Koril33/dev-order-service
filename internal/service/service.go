package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

var (
	ErrSeckillQuantityInvalid = errors.New("秒杀商品每人限购1件，数量必须为1")
	ErrEmptyOrder             = errors.New("订单为空")
	ErrInvalidQuantity        = errors.New("数量非法")
	ErrDuplicateSubmit        = errors.New("请勿重复提交订单")
)

// OrderLine 下单条目（service 层公开类型）
type OrderLine struct {
	ProductID int64
	Quantity  int
}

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

// ---- 下单（支持多明细）----

func (s *Service) CreateOrder(ctx context.Context, userID int64, lines []OrderLine, idempotencyKey string) (string, error) {
	if len(lines) == 0 {
		return "", ErrEmptyOrder
	}
	// 幂等：同一提交标识只允许建一次单（防止网络重试重复下单）
	if idempotencyKey != "" {
		ok, err := s.Cache.MarkIdempotent(ctx, idempotencyKey)
		if err != nil {
			return "", fmt.Errorf("idempotent mark: %w", err)
		}
		if !ok {
			return "", ErrDuplicateSubmit
		}
	}
	now := time.Now()

	var storeItems []store.CreateOrderItem
	var seckillMarked []int64
	type decr struct {
		pid int64
		qty int
	}
	var decrDone []decr

	// 回滚：回补 Redis 库存 + 清除限购标记
	rollback := func() {
		for _, d := range decrDone {
			_ = s.Cache.IncrStock(ctx, d.pid, d.qty)
		}
		for _, pid := range seckillMarked {
			_ = s.Cache.ClearSeckillBought(ctx, userID, pid)
		}
	}

	for _, line := range lines {
		p, err := s.Store.GetProduct(ctx, line.ProductID)
		if err != nil {
			rollback()
			return "", err
		}
		if p.Status != db.ProductLive {
			rollback()
			return "", store.ErrProductNotLive
		}
		if line.Quantity < 1 {
			rollback()
			return "", ErrInvalidQuantity
		}

		active := p.SeckillActive(now)
		price := p.CurrentPrice(now)
		qty := line.Quantity

		// 秒杀：活动进行中才限购 + 数量强制 1
		if active {
			if qty != 1 {
				rollback()
				return "", ErrSeckillQuantityInvalid
			}
			ok, err := s.Cache.MarkSeckillBought(ctx, userID, p.ID)
			if err != nil {
				rollback()
				return "", fmt.Errorf("seckill mark: %w", err)
			}
			if !ok {
				rollback()
				return "", store.ErrSeckillLimited
			}
			seckillMarked = append(seckillMarked, p.ID)
		}

		// 懒加载 Redis 库存
		if stock, _ := s.Cache.GetStock(ctx, p.ID); stock < 0 {
			_ = s.Cache.SetStock(ctx, p.ID, p.Stock)
		}

		// Redis 预扣库存
		after, err := s.Cache.DecrStock(ctx, p.ID, qty)
		if err != nil {
			rollback()
			return "", fmt.Errorf("decr stock: %w", err)
		}
		if after < 0 {
			_ = s.Cache.IncrStock(ctx, p.ID, qty)
			rollback()
			return "", store.ErrStockInsufficient
		}
		decrDone = append(decrDone, decr{pid: p.ID, qty: qty})

		storeItems = append(storeItems, store.CreateOrderItem{
			ProductID: p.ID,
			Name:      p.Name,
			Quantity:  qty,
			Price:     price,
			IsSeckill: active,
		})
	}

	orderNo := uuid.NewString()
	timeout := s.SettingTimeout(ctx, 60)
	expiresAt := now.Add(time.Duration(timeout) * time.Second)

	err := s.Store.CreateOrderTx(ctx, store.CreateOrderParams{
		OrderNo:   orderNo,
		UserID:    userID,
		Items:     storeItems,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		rollback()
		return "", err
	}
	return orderNo, nil
}

// ---- 支付 ----

func (s *Service) PayOrder(ctx context.Context, userID int64, orderNo string) error {
	return s.Store.PayOrderTx(ctx, userID, orderNo)
}

// ---- 取消 ----

func (s *Service) CancelOrder(ctx context.Context, orderNo, reason string) error {
	items, userID, err := s.Store.CancelOrderTx(ctx, orderNo, reason)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return nil // 已支付或已取消，幂等跳过
	}
	for _, it := range items {
		_ = s.Cache.IncrStock(ctx, it.ProductID, it.Quantity)
		_ = s.Cache.ClearSeckillBought(ctx, userID, it.ProductID)
	}
	return nil
}

// ---- 确认收货 ----

func (s *Service) ConfirmOrder(ctx context.Context, userID int64, orderNo string) error {
	return s.Store.ConfirmOrderTx(ctx, userID, orderNo)
}

// ---- 发货 ----

func (s *Service) ShipOrder(ctx context.Context, orderNo string) error {
	return s.Store.ShipOrder(ctx, orderNo)
}
