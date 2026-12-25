package service

import (
	"context"
	"fmt"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// ---- mock store ----

type mockStore struct {
	getProductFn     func(ctx context.Context, id int64) (db.Product, error)
	createOrderTxFn  func(ctx context.Context, p store.CreateOrderParams) error
	payOrderTxFn     func(ctx context.Context, userID int64, orderNo string) error
	cancelOrderTxFn  func(ctx context.Context, orderNo, reason string) ([]db.OrderItem, int64, error)
	confirmOrderTxFn func(ctx context.Context, userID int64, orderNo string) error
	shipOrderFn      func(ctx context.Context, orderNo string) error
	getSettingFn     func(ctx context.Context, key string) (string, error)
	setSettingFn     func(ctx context.Context, key, value string) error
	createUserFn     func(ctx context.Context, username, passwordHash string, balance int) (int64, error)
	findUserFn       func(ctx context.Context, username string) (int64, string, error)
}

func (m *mockStore) GetProduct(ctx context.Context, id int64) (db.Product, error) {
	if m.getProductFn != nil {
		return m.getProductFn(ctx, id)
	}
	return db.Product{ID: id, Name: "test", Category: "test", Price: 100, Stock: 10, IsSeckill: false, Status: db.ProductLive}, nil
}
func (m *mockStore) CreateOrderTx(ctx context.Context, p store.CreateOrderParams) error {
	if m.createOrderTxFn != nil {
		return m.createOrderTxFn(ctx, p)
	}
	return nil
}
func (m *mockStore) PayOrderTx(ctx context.Context, userID int64, orderNo string) error {
	if m.payOrderTxFn != nil {
		return m.payOrderTxFn(ctx, userID, orderNo)
	}
	return nil
}
func (m *mockStore) CancelOrderTx(ctx context.Context, orderNo, reason string) ([]db.OrderItem, int64, error) {
	if m.cancelOrderTxFn != nil {
		return m.cancelOrderTxFn(ctx, orderNo, reason)
	}
	return []db.OrderItem{{ProductID: 1, Quantity: 1}}, 1, nil
}
func (m *mockStore) ConfirmOrderTx(ctx context.Context, userID int64, orderNo string) error {
	if m.confirmOrderTxFn != nil {
		return m.confirmOrderTxFn(ctx, userID, orderNo)
	}
	return nil
}
func (m *mockStore) ShipOrder(ctx context.Context, orderNo string) error {
	if m.shipOrderFn != nil {
		return m.shipOrderFn(ctx, orderNo)
	}
	return nil
}
func (m *mockStore) GetSetting(ctx context.Context, key string) (string, error) {
	if m.getSettingFn != nil {
		return m.getSettingFn(ctx, key)
	}
	return "", nil
}
func (m *mockStore) SetSetting(ctx context.Context, key, value string) error {
	if m.setSettingFn != nil {
		return m.setSettingFn(ctx, key, value)
	}
	return nil
}

// 查询方法（单元测试不涉及，返回空值）
func (m *mockStore) ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error) {
	return nil, 0, nil, nil
}
func (m *mockStore) ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]store.OrderRow, int, error) {
	return nil, 0, nil
}
func (m *mockStore) GetOrder(ctx context.Context, userID int64, orderNo string) (store.OrderDetail, error) {
	return store.OrderDetail{}, nil
}
func (m *mockStore) GetUserBalance(ctx context.Context, userID int64) (int, int, error) {
	return 0, 0, nil
}
func (m *mockStore) Recharge(ctx context.Context, userID int64, amount int) error { return nil }
func (m *mockStore) AdminListProducts(ctx context.Context, page, size int, q, category, status string) ([]db.Product, int, error) {
	return nil, 0, nil
}
func (m *mockStore) AdminCreateProduct(ctx context.Context, p store.AdminProductParams) (int64, error) {
	return 1, nil
}
func (m *mockStore) AdminUpdateProduct(ctx context.Context, p store.AdminProductParams) error { return nil }
func (m *mockStore) AdminAdjustStock(ctx context.Context, productID int64, newStock int) error {
	return nil
}
func (m *mockStore) AdminListOrders(ctx context.Context, q, status, from string, page, size int) ([]store.AdminOrderRow, int, error) {
	return nil, 0, nil
}
func (m *mockStore) AdminExportOrders(ctx context.Context, q, status, from string) ([]store.AdminOrderRow, error) {
	return nil, nil
}
func (m *mockStore) AdminOverview(ctx context.Context) (store.AdminStats, error) {
	return store.AdminStats{StatusCounts: map[string]int{}}, nil
}
func (m *mockStore) FindUserByUsername(ctx context.Context, username string) (int64, string, error) {
	if m.findUserFn != nil {
		return m.findUserFn(ctx, username)
	}
	return 1, "hash", nil
}
func (m *mockStore) CreateUser(ctx context.Context, username, passwordHash string, balance int) (int64, error) {
	if m.createUserFn != nil {
		return m.createUserFn(ctx, username, passwordHash, balance)
	}
	return 1, nil
}
func (m *mockStore) OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error) {
	return "CREATED", 60, nil
}

// ---- mock cache（内存实现）----

type mockCache struct {
	stocks     map[int64]int64
	seckill    map[string]bool
	idempotent map[string]bool
}

func newMockCache() *mockCache {
	return &mockCache{stocks: map[int64]int64{}, seckill: map[string]bool{}, idempotent: map[string]bool{}}
}
func (m *mockCache) Ping(ctx context.Context) error { return nil }
func (m *mockCache) SetStock(ctx context.Context, id int64, stock int) error {
	m.stocks[id] = int64(stock)
	return nil
}
func (m *mockCache) GetStock(ctx context.Context, id int64) (int, error) {
	if v, ok := m.stocks[id]; ok {
		return int(v), nil
	}
	return -1, nil
}
func (m *mockCache) DecrStock(ctx context.Context, id int64, quantity int) (int64, error) {
	m.stocks[id] -= int64(quantity)
	return m.stocks[id], nil
}
func (m *mockCache) IncrStock(ctx context.Context, id int64, quantity int) error {
	m.stocks[id] += int64(quantity)
	return nil
}
func (m *mockCache) MarkSeckillBought(ctx context.Context, uid, pid int64) (bool, error) {
	key := fmt.Sprintf("%d:%d", uid, pid)
	if m.seckill[key] {
		return false, nil
	}
	m.seckill[key] = true
	return true, nil
}
func (m *mockCache) ClearSeckillBought(ctx context.Context, uid, pid int64) error {
	delete(m.seckill, fmt.Sprintf("%d:%d", uid, pid))
	return nil
}
func (m *mockCache) MarkIdempotent(ctx context.Context, key string) (bool, error) {
	if m.idempotent[key] {
		return false, nil
	}
	m.idempotent[key] = true
	return true, nil
}

var _ store.Store = (*mockStore)(nil)
