package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

func line(pid int64, qty int) OrderLine { return OrderLine{ProductID: pid, Quantity: qty} }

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
		return db.Product{ID: id, Name: "seckill", Price: 100, Stock: 10, IsSeckill: true, Status: db.ProductLive}, nil
	}}
	svc := New(st, newMockCache())
	ctx := context.Background()

	_, err := svc.CreateOrder(ctx, 1, []OrderLine{line(1, 1)}, "")
	require.NoError(t, err)
	_, err = svc.CreateOrder(ctx, 1, []OrderLine{line(1, 1)}, "")
	require.ErrorIs(t, err, store.ErrSeckillLimited)
}

// U3 金额计算：行小计 = price × quantity
func TestTotalPriceCalculation(t *testing.T) {
	var got int
	st := &mockStore{
		getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
			return db.Product{ID: id, Price: 100, Stock: 10, Status: db.ProductLive}, nil
		},
		createOrderTxFn: func(ctx context.Context, p store.CreateOrderParams) error {
			got = p.Items[0].Price * p.Items[0].Quantity
			return nil
		},
	}
	svc := New(st, newMockCache())
	_, err := svc.CreateOrder(context.Background(), 1, []OrderLine{line(1, 3)}, "")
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
		return db.Product{ID: id, IsSeckill: true, Price: 100, Stock: 10, Status: db.ProductLive}, nil
	}}
	svc := New(st, newMockCache())
	_, err := svc.CreateOrder(context.Background(), 1, []OrderLine{line(1, 2)}, "")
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

	_, err := svc.CreateOrder(context.Background(), 1, []OrderLine{line(1, 1)}, "")
	require.ErrorIs(t, err, store.ErrStockInsufficient)

	// 库存应补偿回 10（扣 1 后失败又加回 1）
	stock, _ := c.GetStock(context.Background(), 1)
	require.Equal(t, 10, stock)
}

// U5b 故障注入：秒杀商品 PG 失败时，限购标记也要清除
func TestCreateOrderPGFailureClearsSeckill(t *testing.T) {
	st := &mockStore{
		getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
			return db.Product{ID: id, Price: 100, Stock: 10, IsSeckill: true, Status: db.ProductLive}, nil
		},
		createOrderTxFn: func(ctx context.Context, p store.CreateOrderParams) error {
			return store.ErrStockInsufficient
		},
	}
	c := newMockCache()
	svc := New(st, c)
	ctx := context.Background()

	_, err := svc.CreateOrder(ctx, 1, []OrderLine{line(1, 1)}, "")
	require.ErrorIs(t, err, store.ErrStockInsufficient)

	// 限购标记应被清除：可再次购买
	_, err = svc.CreateOrder(ctx, 1, []OrderLine{line(1, 1)}, "")
	require.ErrorIs(t, err, store.ErrStockInsufficient) // 仍失败是 PG 失败，而非限购
	require.NotErrorIs(t, err, store.ErrSeckillLimited)
}

// U6 幂等：相同 idempotency_key 第二次提交被拒
func TestCreateOrderIdempotent(t *testing.T) {
	st := &mockStore{}
	c := newMockCache()
	svc := New(st, c)
	ctx := context.Background()

	_, err := svc.CreateOrder(ctx, 1, []OrderLine{line(1, 1)}, "key-1")
	require.NoError(t, err)
	_, err = svc.CreateOrder(ctx, 1, []OrderLine{line(1, 1)}, "key-1")
	require.ErrorIs(t, err, ErrDuplicateSubmit)
}

// U7 多明细下单：整单金额为各行小计之和
func TestCreateOrderMultiItems(t *testing.T) {
	var total int
	st := &mockStore{
		getProductFn: func(ctx context.Context, id int64) (db.Product, error) {
			return db.Product{ID: id, Price: int(id) * 10, Stock: 100, Status: db.ProductLive}, nil
		},
		createOrderTxFn: func(ctx context.Context, p store.CreateOrderParams) error {
			for _, it := range p.Items {
				total += it.Price * it.Quantity
			}
			return nil
		},
	}
	svc := New(st, newMockCache())
	_, err := svc.CreateOrder(context.Background(), 1, []OrderLine{line(1, 2), line(2, 3)}, "")
	require.NoError(t, err)
	// 商品1：10×2=20，商品2：20×3=60，合计 80
	require.Equal(t, 80, total)
}
