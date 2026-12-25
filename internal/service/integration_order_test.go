//go:build integration

package service

import (
	"context"
	"sync"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// I1 下单成功：订单 + outbox + 库存扣减
func (s *IntegrationSuite) TestCreateOrderSuccess() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)

	orderNo, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(err)
	s.Equal(db.StatusCreated, s.orderStatus(orderNo))
	s.Equal(49, s.productStock(pid))

	var cnt int
	s.Require().NoError(s.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM outbox WHERE event_type=$1", db.EventOrderCreated).Scan(&cnt))
	s.Equal(1, cnt)
}

// I2 库存不足下单失败
func (s *IntegrationSuite) TestCreateOrderStockInsufficient() {
	pid := s.newTestProduct(0, false)
	uid := s.newTestUser(1000)

	_, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.ErrorIs(err, store.ErrStockInsufficient)
	s.Equal(0, s.productStock(pid))
}

// I3 并发不超卖（核心）：100 goroutine 抢 10 件
func (s *IntegrationSuite) TestConcurrentNoOversell() {
	pid := s.newTestProduct(10, false)
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			uid := s.newTestUser(1000)
			if _, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, ""); err == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	s.Equal(10, success, "售出数应等于库存 10")
	s.Equal(0, s.productStock(pid), "库存应归零，不超卖")
}

// I10 并发限购：同一用户并发抢秒杀商品只成功 1 单
func (s *IntegrationSuite) TestConcurrentSeckillLimit() {
	pid := s.newTestProduct(10, true)
	uid := s.newTestUser(1000)
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, ""); err == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	s.Equal(1, success, "同一用户秒杀应只成功 1 单")
}

// I11 取消后可再买（限购标记清除）
func (s *IntegrationSuite) TestSeckillRebuyAfterCancel() {
	pid := s.newTestProduct(10, true)
	uid := s.newTestUser(1000)

	orderNo, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(err)
	s.Require().NoError(s.svc.CancelOrder(context.Background(), orderNo, db.CancelSourceUser))

	_, err = s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.NoError(err, "取消后应可再次购买")
}

// I15 库存按数量扣减（Redis 与 PG 一致）
func (s *IntegrationSuite) TestCreateOrderQuantity() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	_, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 3)}, "")
	s.Require().NoError(err)
	s.Equal(47, s.productStock(pid), "PG 应扣 3 件")
	redisStock, _ := s.c.GetStock(context.Background(), pid)
	s.Equal(47, redisStock, "Redis 应扣 3 件")
}

// I13 Redis 库存虚高，PG 条件更新兜底不超卖
func (s *IntegrationSuite) TestRedisInflatedPGGuards() {
	pid := s.newTestProduct(1, false)
	// 人为把 Redis 库存设高
	s.Require().NoError(s.c.SetStock(context.Background(), pid, 100))

	uid1 := s.newTestUser(1000)
	uid2 := s.newTestUser(1000)

	_, err := s.svc.CreateOrder(context.Background(), uid1, []OrderLine{line(pid, 1)}, "")
	s.NoError(err)
	_, err = s.svc.CreateOrder(context.Background(), uid2, []OrderLine{line(pid, 1)}, "")
	s.ErrorIs(err, store.ErrStockInsufficient, "PG 库存为 0 时第二单应失败")

	s.Equal(0, s.productStock(pid), "PG 库存应归零，不超卖")
}
