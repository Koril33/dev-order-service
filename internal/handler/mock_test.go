package handler

import (
	"context"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/service"
	"github.com/Koril33/dev-order-service/internal/store"
)

// mockOrderService 实现 service.OrderService，用于 handler 测试
type mockOrderService struct {
	loginFn           func(ctx context.Context, username, password string) (int64, error)
	registerFn        func(ctx context.Context, username, password string) (int64, error)
	createOrderFn     func(ctx context.Context, userID int64, items []service.OrderLine, idempotencyKey string) (string, error)
	payOrderFn        func(ctx context.Context, userID int64, orderNo string) error
	cancelOrderFn     func(ctx context.Context, orderNo, reason string) error
	confirmOrderFn    func(ctx context.Context, userID int64, orderNo string) error
	adminCreateFn     func(ctx context.Context, p store.AdminProductParams) (int64, error)
}

func (m *mockOrderService) CreateOrder(ctx context.Context, userID int64, items []service.OrderLine, idempotencyKey string) (string, error) {
	if m.createOrderFn != nil {
		return m.createOrderFn(ctx, userID, items, idempotencyKey)
	}
	return "order1", nil
}
func (m *mockOrderService) PayOrder(ctx context.Context, userID int64, orderNo string) error {
	if m.payOrderFn != nil {
		return m.payOrderFn(ctx, userID, orderNo)
	}
	return nil
}
func (m *mockOrderService) CancelOrder(ctx context.Context, orderNo, reason string) error {
	if m.cancelOrderFn != nil {
		return m.cancelOrderFn(ctx, orderNo, reason)
	}
	return nil
}
func (m *mockOrderService) ConfirmOrder(ctx context.Context, userID int64, orderNo string) error {
	if m.confirmOrderFn != nil {
		return m.confirmOrderFn(ctx, userID, orderNo)
	}
	return nil
}
func (m *mockOrderService) SettingTimeout(ctx context.Context, def int) int { return def }
func (m *mockOrderService) SetSettingTimeout(ctx context.Context, seconds int) error {
	return nil
}
func (m *mockOrderService) ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error) {
	return nil, 0, nil, nil
}
func (m *mockOrderService) GetProduct(ctx context.Context, id int64) (db.Product, error) {
	return db.Product{}, nil
}
func (m *mockOrderService) ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]store.OrderRow, int, error) {
	return nil, 0, nil
}
func (m *mockOrderService) GetOrder(ctx context.Context, userID int64, orderNo string) (store.OrderDetail, error) {
	return store.OrderDetail{}, nil
}
func (m *mockOrderService) GetUser(ctx context.Context, userID int64) (int, int, error) {
	return 0, 0, nil
}
func (m *mockOrderService) Recharge(ctx context.Context, userID int64, amount int) error {
	return nil
}
func (m *mockOrderService) AdminListProducts(ctx context.Context, page, size int, q, category, status string) ([]db.Product, int, error) {
	return nil, 0, nil
}
func (m *mockOrderService) AdminCreateProduct(ctx context.Context, p store.AdminProductParams) (int64, error) {
	if m.adminCreateFn != nil {
		return m.adminCreateFn(ctx, p)
	}
	return 1, nil
}
func (m *mockOrderService) AdminUpdateProduct(ctx context.Context, p store.AdminProductParams) error {
	return nil
}
func (m *mockOrderService) AdminAdjustStock(ctx context.Context, productID int64, newStock int) error {
	return nil
}
func (m *mockOrderService) AdminListOrders(ctx context.Context, q, status, from string, page, size int) ([]store.AdminOrderRow, int, error) {
	return nil, 0, nil
}
func (m *mockOrderService) AdminExportOrders(ctx context.Context, q, status, from string) ([]store.AdminOrderRow, error) {
	return nil, nil
}
func (m *mockOrderService) AdminOverview(ctx context.Context) (store.AdminStats, error) {
	return store.AdminStats{StatusCounts: map[string]int{}}, nil
}
func (m *mockOrderService) GetBrand(ctx context.Context) (service.Brand, error) {
	return service.Brand{Name: "商城", Mode: "图文"}, nil
}
func (m *mockOrderService) SetBrand(ctx context.Context, b service.Brand) error { return nil }
func (m *mockOrderService) Login(ctx context.Context, username, password string) (int64, error) {
	if m.loginFn != nil {
		return m.loginFn(ctx, username, password)
	}
	return 1, nil
}
func (m *mockOrderService) Register(ctx context.Context, username, password string) (int64, error) {
	if m.registerFn != nil {
		return m.registerFn(ctx, username, password)
	}
	return 1, nil
}
func (m *mockOrderService) OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error) {
	return "CREATED", 60, nil
}

var _ service.OrderService = (*mockOrderService)(nil)
