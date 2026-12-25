//go:build integration

package service

import (
	"context"

	"github.com/Koril33/dev-order-service/internal/db"
)

// 直接插入指定价格的商品（用于排序测试）
func (s *IntegrationSuite) newTestProductWithPrice(stock, price int) int64 {
	ctx := context.Background()
	var id int64
	err := s.pool.QueryRow(ctx,
		"INSERT INTO products(name, category, price, stock, is_seckill) VALUES('p','test',$1,$2,false) RETURNING id",
		price, stock).Scan(&id)
	s.Require().NoError(err)
	s.Require().NoError(s.c.SetStock(ctx, id, stock))
	return id
}

// 查询测试 1：ListOrders 的 created_at 非空（防 bug 1 回归）
func (s *IntegrationSuite) TestListOrdersCreatedAtNotEmpty() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(err)

	orders, total, err := s.svc.ListOrders(context.Background(), uid, "", "", 1, 10)
	s.Require().NoError(err)
	s.Equal(1, total)
	s.Require().Len(orders, 1)
	s.Equal(orderNo, orders[0].OrderNo)
	s.NotEmpty(orders[0].CreatedAt, "created_at 不应为空（防 timestamptz 扫描 bug 回归）")
}

// 查询测试 2：ListOrders 按状态筛选
func (s *IntegrationSuite) TestListOrdersFilterByStatus() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo1, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	orderNo2, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(s.svc.PayOrder(context.Background(), uid, orderNo2))

	// 筛选 CREATED
	orders, total, err := s.svc.ListOrders(context.Background(), uid, "", db.StatusCreated, 1, 10)
	s.Require().NoError(err)
	s.Equal(1, total)
	s.Require().Len(orders, 1)
	s.Equal(orderNo1, orders[0].OrderNo)

	// 筛选 PAID
	orders, total, err = s.svc.ListOrders(context.Background(), uid, "", db.StatusPaid, 1, 10)
	s.Require().NoError(err)
	s.Equal(1, total)
	s.Require().Len(orders, 1)
	s.Equal(orderNo2, orders[0].OrderNo)
}

// 查询测试 3：ListProducts 分页 + 排序
func (s *IntegrationSuite) TestListProductsPagination() {
	ctx := context.Background()
	s.newTestProductWithPrice(10, 300)
	s.newTestProductWithPrice(10, 100)
	s.newTestProductWithPrice(10, 500)
	s.newTestProductWithPrice(10, 200)
	s.newTestProductWithPrice(10, 400)

	// 价格升序，第一页 2 个
	products, total, _, err := s.svc.ListProducts(ctx, "", "", "price_asc", 1, 2)
	s.Require().NoError(err)
	s.Equal(5, total)
	s.Require().Len(products, 2)
	s.Equal(100, products[0].Price)
	s.Equal(200, products[1].Price)

	// 价格降序，第一页 1 个（应是最贵的 500）
	products, _, _, err = s.svc.ListProducts(ctx, "", "", "price_desc", 1, 1)
	s.Require().NoError(err)
	s.Require().Len(products, 1)
	s.Equal(500, products[0].Price)
}

// 查询测试 4：GetOrder 返回完整详情
func (s *IntegrationSuite) TestGetOrderDetail() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 2)}, "")
	s.Require().NoError(s.svc.PayOrder(context.Background(), uid, orderNo))

	detail, err := s.svc.GetOrder(context.Background(), uid, orderNo)
	s.Require().NoError(err)
	s.Equal(orderNo, detail.OrderNo)
	s.Require().Len(detail.Items, 1)
	s.Equal(2, detail.Items[0].Quantity)
	s.Equal(200, detail.TotalPrice)
	s.Equal(db.StatusPaid, detail.Status)
	s.NotEmpty(detail.CreatedAt)
	s.NotNil(detail.PaidAt, "已支付订单 PaidAt 不应为空")
}
