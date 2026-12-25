package handler

import (
	"context"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/service"
	"github.com/Koril33/dev-order-service/internal/store"
)

// mockOrderService 实现 service.OrderService，用于 handler 测试
type mockOrderService struct {
	loginFn        func(ctx context.Context, username, password string) (int64, error)
	registerFn     func(ctx context.Context, username, password string) (int64, error)
	createOrderFn  func(ctx context.Context, userID, productID int64, quantity int) (string, error)
	payOrderFn     func(ctx context.Context, userID int64, orderNo string) error
	adminCreateFn  func(ctx context.Context, name, category string, price, stock int, isSeckill bool) (int64, error)
}

func (m *mockOrderService) CreateOrder(ctx context.Context, userID, productID int64, quantity int) (string, error) {
	if m.createOrderFn != nil {
		return m.createOrderFn(ctx, userID, productID, quantity)
	}
	return "order1", nil
}
func (m *mockOrderService) PayOrder(ctx context.Context, userID int64, orderNo string) error {
	if m.payOrderFn != nil {
		return m.payOrderFn(ctx, userID, orderNo)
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
func (m *mockOrderService) AdminListProducts(ctx context.Context, page, size int) ([]db.Product, int, error) {
	return nil, 0, nil
}
func (m *mockOrderService) AdminCreateProduct(ctx context.Context, name, category string, price, stock int, isSeckill bool) (int64, error) {
	if m.adminCreateFn != nil {
		return m.adminCreateFn(ctx, name, category, price, stock, isSeckill)
	}
	return 1, nil
}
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
func (m *mockOrderService) CancelOrder(ctx context.Context, orderNo string) error { return nil }

var _ service.OrderService = (*mockOrderService)(nil)
