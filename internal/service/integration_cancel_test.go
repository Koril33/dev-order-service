//go:build integration

package service

import (
	"context"
	"sync"

	"github.com/Koril33/dev-order-service/internal/db"
)

// I7 超时取消回补库存
func (s *IntegrationSuite) TestCancelOrderRestock() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	s.Require().NoError(s.svc.CancelOrder(context.Background(), orderNo, db.CancelSourceUser))
	s.Equal(db.StatusCancelled, s.orderStatus(orderNo))
	s.Equal(50, s.productStock(pid), "取消后库存应回补到 50")
}

// I8 重复取消（幂等）：库存不重复回补
func (s *IntegrationSuite) TestRepeatCancel() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(s.svc.CancelOrder(context.Background(), orderNo, db.CancelSourceUser))

	s.Require().NoError(s.svc.CancelOrder(context.Background(), orderNo, db.CancelSourceUser)) // 第二次取消静默跳过
	s.Equal(50, s.productStock(pid), "重复取消库存不重复回补")
}

// I9 支付 vs 取消竞争：三者一致，多轮循环
func (s *IntegrationSuite) TestPayCancelRace() {
	for round := 0; round < 50; round++ {
		pid := s.newTestProduct(50, false)
		uid := s.newTestUser(1000)
		orderNo, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
		s.Require().NoError(err)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); _ = s.svc.PayOrder(context.Background(), uid, orderNo) }()
		go func() { defer wg.Done(); _ = s.svc.CancelOrder(context.Background(), orderNo, db.CancelSourceUser) }()
		wg.Wait()

		status := s.orderStatus(orderNo)
		balance := s.userBalance(uid)
		stock := s.productStock(pid)

		// 状态只能是 PAID 或 CANCELLED（不可能两者都是）
		s.True(status == db.StatusPaid || status == db.StatusCancelled,
			"round %d: 状态非法 %s", round, status)

		// 三者必须一致
		if status == db.StatusPaid {
			s.Equal(900, balance, "round %d: 已支付但余额未扣", round)
			s.Equal(49, stock, "round %d: 已支付但库存未扣", round)
		} else {
			s.Equal(1000, balance, "round %d: 已取消但余额被扣", round)
			s.Equal(50, stock, "round %d: 已取消但库存未回补", round)
		}
	}
}
