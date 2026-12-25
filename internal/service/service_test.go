package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// U1 余额不足拒绝支付
func TestPayOrderBalanceInsufficient(t *testing.T) {
	st := &mockStore{payOrderTxFn: func(ctx context.Context, userID int64, orderNo string) error {
		return store.ErrBalanceInsufficient
	}}
	svc := New(st, newMockCache())
	err := svc.PayOrder(context.Background(), 1, "o1")
	require.ErrorIs(t, err, store.ErrBalanceInsufficient)
}

// U2 秒杀限购：同一用户第二次购买被拒
func TestSeckillLimited(t *testing.T) {
	st := &mockStore{getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
		return db.Product{ID: id, Name: "seckill", Price: 100, Stock: 10, IsSeckill: true}, nil
	}}
	svc := New(st, newMockCache())
	ctx := context.Background()

	_, err := svc.CreateOrder(ctx, 1, 1, 1)
	require.NoError(t, err)
	_, err = svc.CreateOrder(ctx, 1, 1, 1)
	require.ErrorIs(t, err, store.ErrSeckillLimited)
}

// U3 金额计算：total_price = price × quantity
func TestTotalPriceCalculation(t *testing.T) {
	var got int
	st := &mockStore{
		getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
			return db.Product{ID: id, Price: 100, Stock: 10}, nil
		},
		createOrderTxFn: func(ctx context.Context, p store.CreateOrderParams) error {
			got = p.TotalPrice
			return nil
		},
	}
	svc := New(st, newMockCache())
	_, err := svc.CreateOrder(context.Background(), 1, 1, 3)
	require.NoError(t, err)
	require.Equal(t, 300, got)
}

// U4 支付超时默认值回退
func TestSettingTimeoutDefault(t *testing.T) {
	st := &mockStore{getSettingFn: func(ctx context.Context, key string) (string, error) {
		return "", nil
	}}
	svc := New(st, newMockCache())
	require.Equal(t, 60, svc.SettingTimeout(context.Background(), 60))
}

// U2b 秒杀商品数量必须为 1
func TestSeckillQuantityInvalid(t *testing.T) {
	st := &mockStore{getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
		return db.Product{ID: id, IsSeckill: true, Price: 100, Stock: 10}, nil
	}}
	svc := New(st, newMockCache())
	_, err := svc.CreateOrder(context.Background(), 1, 1, 2)
	require.ErrorIs(t, err, ErrSeckillQuantityInvalid)
}

// U5 故障注入：Redis 扣减成功但 PG 事务失败 → 补偿回补库存
func TestCreateOrderPGFailureCompensates(t *testing.T) {
	st := &mockStore{createOrderTxFn: func(ctx context.Context, p store.CreateOrderParams) error {
		return store.ErrStockInsufficient // 模拟 PG 事务失败
	}}
	c := newMockCache()
	c.stocks[1] = 10 // 预热库存 10
	svc := New(st, c)

	_, err := svc.CreateOrder(context.Background(), 1, 1, 1)
	require.ErrorIs(t, err, store.ErrStockInsufficient)

	// 库存应补偿回 10（扣 1 后失败又加回 1）
	stock, _ := c.GetStock(context.Background(), 1)
	require.Equal(t, 10, stock)
}

// U5b 故障注入：秒杀商品 PG 失败时，限购标记也要清除
func TestCreateOrderPGFailureClearsSeckill(t *testing.T) {
	st := &mockStore{
		getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
			return db.Product{ID: id, Price: 100, Stock: 10, IsSeckill: true}, nil
		},
		createOrderTxFn: func(ctx context.Context, p store.CreateOrderParams) error {
			return store.ErrStockInsufficient
		},
	}
	c := newMockCache()
	svc := New(st, c)
	ctx := context.Background()

	_, err := svc.CreateOrder(ctx, 1, 1, 1)
	require.ErrorIs(t, err, store.ErrStockInsufficient)

	// 限购标记应被清除：可再次购买
	_, err = svc.CreateOrder(ctx, 1, 1, 1)
	require.ErrorIs(t, err, store.ErrStockInsufficient) // 仍失败是 PG 失败，而非限购
	require.NotErrorIs(t, err, store.ErrSeckillLimited)
}
