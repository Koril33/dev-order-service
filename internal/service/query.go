package service

import (
	"context"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// Brand 商城品牌外观
type Brand struct {
	Name string
	Logo string
	Mode string // 图文 / 纯文字 / 仅标识
}

// OrderService 是 handler 依赖的业务接口（可 mock）
type OrderService interface {
	// 业务
	CreateOrder(ctx context.Context, userID int64, items []OrderLine, idempotencyKey string) (string, error)
	PayOrder(ctx context.Context, userID int64, orderNo string) error
	CancelOrder(ctx context.Context, orderNo, reason string) error
	ConfirmOrder(ctx context.Context, userID int64, orderNo string) error
	SettingTimeout(ctx context.Context, def int) int
	SetSettingTimeout(ctx context.Context, seconds int) error

	// 查询
	ListProducts(ctx context.Context, q, category, sort string, page, size int) ([]db.Product, int, []string, error)
	GetProduct(ctx context.Context, id int64) (db.Product, error)
	ListOrders(ctx context.Context, userID int64, q, status string, page, size int) ([]store.OrderRow, int, error)
	GetOrder(ctx context.Context, userID int64, orderNo string) (store.OrderDetail, error)
	GetUser(ctx context.Context, userID int64) (int, int, error)
	Recharge(ctx context.Context, userID int64, amount int) error

	// 后台
	AdminListProducts(ctx context.Context, page, size int, q, category, status string) ([]db.Product, int, error)
	AdminCreateProduct(ctx context.Context, p store.AdminProductParams) (int64, error)
	AdminUpdateProduct(ctx context.Context, p store.AdminProductParams) error
	AdminAdjustStock(ctx context.Context, productID int64, newStock int) error
	AdminListOrders(ctx context.Context, q, status, from string, page, size int) ([]store.AdminOrderRow, int, error)
	AdminExportOrders(ctx context.Context, q, status, from string) ([]store.AdminOrderRow, error)
	AdminOverview(ctx context.Context) (store.AdminStats, error)

	// 品牌
	GetBrand(ctx context.Context) (Brand, error)
	SetBrand(ctx context.Context, b Brand) error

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

func (s *Service) OrderStatusRemain(ctx context.Context, userID int64, orderNo string) (string, int, error) {
	return s.Store.OrderStatusRemain(ctx, userID, orderNo)
}

// ---- 后台 ----

func (s *Service) AdminListProducts(ctx context.Context, page, size int, q, category, status string) ([]db.Product, int, error) {
	return s.Store.AdminListProducts(ctx, page, size, q, category, status)
}

// AdminCreateProduct 上架商品 + Redis 预热库存
func (s *Service) AdminCreateProduct(ctx context.Context, p store.AdminProductParams) (int64, error) {
	if p.Status == "" {
		p.Status = db.ProductLive
	}
	id, err := s.Store.AdminCreateProduct(ctx, p)
	if err != nil {
		return 0, err
	}
	_ = s.Cache.SetStock(ctx, id, p.Stock)
	return id, nil
}

func (s *Service) AdminUpdateProduct(ctx context.Context, p store.AdminProductParams) error {
	if err := s.Store.AdminUpdateProduct(ctx, p); err != nil {
		return err
	}
	_ = s.Cache.SetStock(ctx, p.ID, p.Stock)
	return nil
}

// AdminAdjustStock 调整库存 + 同步 Redis
func (s *Service) AdminAdjustStock(ctx context.Context, productID int64, newStock int) error {
	if err := s.Store.AdminAdjustStock(ctx, productID, newStock); err != nil {
		return err
	}
	_ = s.Cache.SetStock(ctx, productID, newStock)
	return nil
}

func (s *Service) AdminListOrders(ctx context.Context, q, status, from string, page, size int) ([]store.AdminOrderRow, int, error) {
	return s.Store.AdminListOrders(ctx, q, status, from, page, size)
}

func (s *Service) AdminExportOrders(ctx context.Context, q, status, from string) ([]store.AdminOrderRow, error) {
	return s.Store.AdminExportOrders(ctx, q, status, from)
}

func (s *Service) AdminOverview(ctx context.Context) (store.AdminStats, error) {
	return s.Store.AdminOverview(ctx)
}

// ---- 品牌 ----

const (
	settingBrandName = "brand_name"
	settingBrandLogo = "brand_logo"
	settingBrandMode = "brand_mode"
)

func (s *Service) GetBrand(ctx context.Context) (Brand, error) {
	name, _ := s.Store.GetSetting(ctx, settingBrandName)
	logo, _ := s.Store.GetSetting(ctx, settingBrandLogo)
	mode, _ := s.Store.GetSetting(ctx, settingBrandMode)
	if name == "" {
		name = "商城"
	}
	if mode == "" {
		mode = "图文"
	}
	return Brand{Name: name, Logo: logo, Mode: mode}, nil
}

func (s *Service) SetBrand(ctx context.Context, b Brand) error {
	if err := s.Store.SetSetting(ctx, settingBrandName, b.Name); err != nil {
		return err
	}
	if err := s.Store.SetSetting(ctx, settingBrandLogo, b.Logo); err != nil {
		return err
	}
	return s.Store.SetSetting(ctx, settingBrandMode, b.Mode)
}
