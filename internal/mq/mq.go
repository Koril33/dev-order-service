package mq

import (
	"context"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	QueueShipped = "order.shipped" // 发货队列（支付后）
	QueueTimeout = "order.timeout" // 超时队列（下单后延迟投递，到期取消）
)

type MQ struct {
	conn *amqp.Connection
	ch   *amqp.Channel
}

// New 连接并声明两个 quorum 队列（RabbitMQ 4.4 原生延迟投递需要 quorum）
func New(url string) (*MQ, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("amqp dial: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("amqp channel: %w", err)
	}
	args := amqp.Table{"x-queue-type": "quorum"}
	for _, q := range []string{QueueShipped, QueueTimeout} {
		if _, err := ch.QueueDeclare(q, true, false, false, false, args); err != nil {
			conn.Close()
			return nil, fmt.Errorf("declare %s: %w", q, err)
		}
	}
	return &MQ{conn: conn, ch: ch}, nil
}

// Publish 发布消息到指定队列。delay>0 时用 x-opt-delivery-time 延迟投递（RabbitMQ 4.4 原生）
func (m *MQ) Publish(ctx context.Context, queue string, body []byte, delay time.Duration) error {
	pub := amqp.Publishing{
		ContentType:  "application/json",
		Body:         body,
		DeliveryMode: amqp.Persistent,
		Headers:      amqp.Table{},
	}
	if delay > 0 {
		pub.Headers["x-opt-delivery-time"] = time.Now().Add(delay).UnixMilli()
	}
	return m.ch.PublishWithContext(ctx, "", queue, false, false, pub)
}

// Consume 开始消费，返回投递通道（调用方手动 ack）
func (m *MQ) Consume(queue string) (<-chan amqp.Delivery, error) {
	return m.ch.Consume(queue, "", false, false, false, false, nil)
}

func (m *MQ) Close() {
	if m.ch != nil {
		m.ch.Close()
	}
	if m.conn != nil {
		m.conn.Close()
	}
}
