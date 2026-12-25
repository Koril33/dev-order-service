//go:build integration

package service

import (
	"context"
	"sync"
	"time"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

// I4 支付成功：CREATED→PAID + 余额扣减 + outbox
func (s *IntegrationSuite) TestPayOrderSuccess() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(err)

	s.Require().NoError(s.svc.PayOrder(context.Background(), uid, orderNo))
	s.Equal(db.StatusPaid, s.orderStatus(orderNo))
	s.Equal(900, s.userBalance(uid)) // 1000 - 100

	var cnt int
	s.Require().NoError(s.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM outbox WHERE event_type=$1", db.EventOrderPaid).Scan(&cnt))
	s.Equal(1, cnt)
}

// I5 重复支付（先后）：余额只扣一次
func (s *IntegrationSuite) TestRepeatPayOrder() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(s.svc.PayOrder(context.Background(), uid, orderNo))

	err := s.svc.PayOrder(context.Background(), uid, orderNo)
	s.ErrorIs(err, store.ErrOrderNotPayable)
	s.Equal(900, s.userBalance(uid), "余额只扣一次")
}

// I6 重复支付（并发）：余额只扣一次
func (s *IntegrationSuite) TestConcurrentRepeatPay() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.svc.PayOrder(context.Background(), uid, orderNo)
		}()
	}
	wg.Wait()

	s.Equal(900, s.userBalance(uid), "并发重复支付余额只扣一次")
}

// I12 余额并发支付：余额只够 1 单，两单并发支付只成功 1 单
func (s *IntegrationSuite) TestConcurrentPayBalanceLimit() {
	pid := s.newTestProduct(10, false)
	uid := s.newTestUser(100) // 余额只够 1 单（价格 100）
	orderNo1, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	orderNo2, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for _, no := range []string{orderNo1, orderNo2} {
		wg.Add(1)
		go func(orderNo string) {
			defer wg.Done()
			if s.svc.PayOrder(context.Background(), uid, orderNo) == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}(no)
	}
	wg.Wait()

	s.Equal(1, success, "余额只够 1 单，应只成功 1 单")
	s.Equal(0, s.userBalance(uid))
}

// I14 ShipOrder：未支付订单不能发货
func (s *IntegrationSuite) TestShipOrderNotPaid() {
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	s.Require().NoError(s.svc.ShipOrder(context.Background(), orderNo))
	s.Equal(db.StatusCreated, s.orderStatus(orderNo), "未支付订单发货后状态应仍为 CREATED")
}

// I16 超时订单无法支付（expires_at 过期后拒绝）
func (s *IntegrationSuite) TestPayExpiredOrder() {
	s.Require().NoError(s.svc.SetSettingTimeout(context.Background(), 1))
	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, _ := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")

	time.Sleep(2 * time.Second) // 等订单超时
	err := s.svc.PayOrder(context.Background(), uid, orderNo)
	s.ErrorIs(err, store.ErrOrderExpired)
}
