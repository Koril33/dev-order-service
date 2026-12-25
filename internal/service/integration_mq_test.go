//go:build integration

package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/mq"
	"github.com/Koril33/dev-order-service/internal/outbox"
	"github.com/Koril33/dev-order-service/internal/store"
)

// E1 超时取消完整链路：下单 → 发件箱 → 延迟队列 → 消费 → 取消
func (s *IntegrationSuite) TestTimeoutCancelViaMQ() {
	ctx := context.Background()
	// 支付超时 1 秒（加速测试）
	s.Require().NoError(s.svc.SetSettingTimeout(ctx, 1))

	pid := s.newTestProduct(50, false)
	uid := s.newTestUser(1000)
	orderNo, err := s.svc.CreateOrder(ctx, uid, []OrderLine{line(pid, 1)}, "")
	s.Require().NoError(err)

	// 发件箱投递到延迟队列（1 秒延迟）
	m, err := mq.New(getenv("TEST_MQ_URL", "amqp://admin:123456@192.168.0.202:5672/test"))
	s.Require().NoError(err)
	defer m.Close()
	outbox.RelayPending(ctx, s.pool, m)

	// 消费延迟队列（模拟 worker）
	msgs, err := m.Consume(mq.QueueTimeout)
	s.Require().NoError(err)
	select {
	case msg := <-msgs:
		var om outbox.Message
		s.Require().NoError(json.Unmarshal(msg.Body, &om))
		s.Require().NoError(s.svc.CancelOrder(ctx, om.OrderNo, db.CancelSourceTimeout))
		s.Require().NoError(msg.Ack(false))
	case <-time.After(10 * time.Second):
		s.Fail("未收到超时消息")
	}

	s.Equal(db.StatusCancelled, s.orderStatus(orderNo))
	s.Equal(50, s.productStock(pid), "取消后库存应回补")
}

// E2 下单失败时无孤儿数据（订单与 outbox 原子）
func (s *IntegrationSuite) TestCreateOrderFailureNoOutbox() {
	pid := s.newTestProduct(0, false) // 库存 0
	uid := s.newTestUser(1000)

	_, err := s.svc.CreateOrder(context.Background(), uid, []OrderLine{line(pid, 1)}, "")
	s.ErrorIs(err, store.ErrStockInsufficient)

	var cnt int
	s.Require().NoError(s.pool.QueryRow(context.Background(), "SELECT count(*) FROM outbox").Scan(&cnt))
	s.Equal(0, cnt, "下单失败不应有 outbox 残留")
}
