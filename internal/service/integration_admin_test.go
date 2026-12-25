//go:build integration

package service

import (
	"context"
	"time"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// 创建带秒杀活动时间/活动价的商品
func (s *IntegrationSuite) newSeckillProduct(stock, price, seckillPrice int, start, end *time.Time) int64 {
	ctx := context.Background()
	var id int64
	err := s.pool.QueryRow(ctx,
		"INSERT INTO products(name, category, price, stock, is_seckill, seckill_price, seckill_start_at, seckill_end_at) VALUES('s','test',$1,$2,true,$3,$4,$5) RETURNING id",
		price, stock, seckillPrice, start, end).Scan(&id)
	s.Require().NoError(err)
	s.Require().NoError(s.c.SetStock(ctx, id, stock))
	return id
}

// I16 多明细订单：整单金额 = 各行小计之和，逐商品扣库存
func (s *IntegrationSuite) TestCreateOrderMultiItems() {
	pid1 := s.newTestProduct(50, false)
	pid2 := s.newTestProduct(30, false)
	uid := s.newTestUser(1000)

	orderNo, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid1, 2), line(pid2, 3)}, "")
	s.Require().NoError(err)

	detail, err := s.svc.GetOrder(context.Background(), uid, orderNo)
	s.Require().NoError(err)
	s.Require().Len(detail.Items, 2)
	s.Equal(2, detail.Items[0].Quantity)
	s.Equal(3, detail.Items[1].Quantity)
	// 商品均为 100 元：100×2 + 100×3 = 500
	s.Equal(500, detail.TotalPrice)

	s.Equal(48, s.productStock(pid1))
	s.Equal(27, s.productStock(pid2))
}

// I17 下架/草稿商品不可购买
func (s *IntegrationSuite) TestProductStatusNotLive() {
	pid := s.newTestProduct(10, false)
	// 下架
	s.Require().NoError(s.svc.AdminUpdateProduct(context.Background(), store.AdminProductParams{
		ID: pid, Name: "p", Category: "test", Price: 100, Stock: 10, Status: db.ProductOffline,
	}))
	uid := s.newTestUser(1000)
	_, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.ErrorIs(err, store.ErrProductNotLive)
	s.Equal(10, s.productStock(pid), "下架商品不应扣库存")
}

// I18 后台库存调整 + Redis 同步
func (s *IntegrationSuite) TestAdminAdjustStock() {
	pid := s.newTestProduct(10, false)
	s.Require().NoError(s.svc.AdminAdjustStock(context.Background(), pid, 25))
	s.Equal(25, s.productStock(pid))
	redisStock, _ := s.c.GetStock(context.Background(), pid)
	s.Equal(25, redisStock)
}

// I19 后台全站订单查询与导出
func (s *IntegrationSuite) TestAdminListOrders() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	rows, total, err := s.svc.AdminListOrders(context.Background(), "", "", "", 1, 20)
	s.Require().NoError(err)
	s.Equal(1, total)
	s.Require().Len(rows, 1)
	s.Equal(orderNo, rows[0].OrderNo)
	s.Require().Len(rows[0].Items, 1)

	exported, err := s.svc.AdminExportOrders(context.Background(), "", "", "")
	s.Require().NoError(err)
	s.Len(exported, 1)
}

// I20 秒杀活动价：进行中取活动价，已结束取日常价
func (s *IntegrationSuite) TestSeckillPriceByWindow() {
	now := time.Now()
	// 进行中
	start := now.Add(-time.Hour)
	end := now.Add(time.Hour)
	pid1 := s.newSeckillProduct(10, 100, 50, &start, &end)

	uid := s.newTestUser(1000)
	orderNo1, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid1, 1)}, "")
	s.Require().NoError(err)
	d1, _ := s.svc.GetOrder(context.Background(), uid, orderNo1)
	s.Equal(50, d1.TotalPrice, "进行中秒杀应按活动价 50 计")

	// 已结束
	start2 := now.Add(-2 * time.Hour)
	end2 := now.Add(-time.Hour)
	pid2 := s.newSeckillProduct(10, 100, 50, &start2, &end2)
	orderNo2, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid2, 1)}, "")
	s.Require().NoError(err)
	d2, _ := s.svc.GetOrder(context.Background(), uid, orderNo2)
	s.Equal(100, d2.TotalPrice, "已结束秒杀应按日常价 100 计，且不再限购")
}

// I21 确认收货：SHIPPED → COMPLETED
func (s *IntegrationSuite) TestConfirmOrder() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(s.svc.PayOrder(context.Background(), uid, orderNo))
	s.Require().NoError(s.svc.ShipOrder(context.Background(), orderNo))

	s.Require().NoError(s.svc.ConfirmOrder(context.Background(), uid, orderNo))
	s.Equal(db.StatusCompleted, s.orderStatus(orderNo))

	// 重复确认幂等（返回错误，但不改变状态）
	s.Error(s.svc.ConfirmOrder(context.Background(), uid, orderNo))
	s.Equal(db.StatusCompleted, s.orderStatus(orderNo))
}

// I22 运营概览统计
func (s *IntegrationSuite) TestAdminOverview() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	_, _ = s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	stats, err := s.svc.AdminOverview(context.Background())
	s.Require().NoError(err)
	s.Equal(1, stats.TodayOrders)
	s.Equal(1, stats.Pending)
	s.Len(stats.Last7Days, 7)
	s.Equal(1, stats.StatusCounts["CREATED"])
}

// I23 品牌设置读写
func (s *IntegrationSuite) TestBrandSettings() {
	s.Require().NoError(s.svc.SetBrand(context.Background(), Brand{Name: "测试商城", Logo: "", Mode: "纯文字"}))
	b, err := s.svc.GetBrand(context.Background())
	s.Require().NoError(err)
	s.Equal("测试商城", b.Name)
	s.Equal("纯文字", b.Mode)
}
