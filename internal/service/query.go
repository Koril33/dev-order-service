package service

import (
	"context"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// OrderService 是 handler 依赖的业务接口（可 mock）
type OrderService interface {
	// 业务
	CreateOrder(ctx context.Context, userID, productID int64, quantity int) (string, error)
	PayOrder(ctx context.Context, userID int64, orderNo string) error
	CancelOrder(ctx context.Context, orderNo string) error
	SettingTimeout(ctx context.Context, def int) int
	SetSettingTimeout(ctx context.Context, seconds int) error

	// 查询
	ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error)
	GetProduct(ctx context.Context, id int64) (db.Product, error)
	ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]store.OrderRow, int, error)
	GetOrder(ctx context.Context, userID int64, orderNo string) (store.OrderDetail, error)
	GetUser(ctx context.Context, userID int64) (int, int, error)
	Recharge(ctx context.Context, userID int64, amount int) error
	AdminListProducts(ctx context.Context, page, size int) ([]db.Product, int, error)
	AdminCreateProduct(ctx context.Context, name, category string, price, stock int, isSeckill bool) (int64, error)

	// 认证
	Login(ctx context.Context, username, password string) (int64, error)
	Register(ctx context.Context, username, password string) (int64, error)

	// 订单状态（供 htmx 轮询）
	OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error)
}

// ---- 查询方法（委托 store）----

func (s *Service) ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error) {
	return s.Store.ListProducts(ctx, q, category, sort, page, size)
}

func (s *Service) GetProduct(ctx context.Context, id int64) (db.Product, error) {
	return s.Store.GetProduct(ctx, id)
}

func (s *Service) ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]store.OrderRow, int, error) {
	return s.Store.ListOrders(ctx, userID, q, status, page, size)
}

func (s *Service) GetOrder(ctx context.Context, userID int64, orderNo string) (store.OrderDetail, error) {
	return s.Store.GetOrder(ctx, userID, orderNo)
}

func (s *Service) GetUser(ctx context.Context, userID int64) (int, int, error) {
	return s.Store.GetUserBalance(ctx, userID)
}

func (s *Service) Recharge(ctx context.Context, userID int64, amount int) error {
	return s.Store.Recharge(ctx, userID, amount)
}

func (s *Service) AdminListProducts(ctx context.Context, page, size int) ([]db.Product, int, error) {
	return s.Store.AdminListProducts(ctx, page, size)
}

func (s *Service) OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error) {
	return s.Store.OrderStatusRemain(ctx, userID, orderNo)
}

// AdminCreateProduct 上架商品 + Redis 预热库存
func (s *Service) AdminCreateProduct(ctx context.Context, name, category string, price, stock int, isSeckill bool) (int64, error) {
	id, err := s.Store.AdminCreateProduct(ctx, name, category, price, stock, isSeckill)
	if err != nil {
		return 0, err
	}
	_ = s.Cache.SetStock(ctx, id, stock)
	return id, nil
}
