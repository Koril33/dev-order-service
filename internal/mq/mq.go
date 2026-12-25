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
	QueueDLQ     = "order.dlq"     // 死信队列（重试超限）
)

const MaxRetry = 3 // 消费失败最大重试次数（Nack requeue 次数）

type MQ struct {
	conn    *amqp.Connection
	ch      *amqp.Channel
	confirms chan amqp.Confirmation
}

// New 连接并声明队列（quorum 类型，RabbitMQ 4.4 原生延迟投递需要 quorum）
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
	for _, q := range []string{QueueShipped, QueueTimeout, QueueDLQ} {
		if _, err := ch.QueueDeclare(q, true, false, false, false, args); err != nil {
			conn.Close()
			return nil, fmt.Errorf("declare %s: %w", q, err)
		}
	}
	// 开启发布确认
	if err := ch.Confirm(false); err != nil {
		conn.Close()
		return nil, fmt.Errorf("confirm mode: %w", err)
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	return &MQ{conn: conn, ch: ch, confirms: confirms}, nil
}

// Publish 发布消息到指定队列。deliverAt 非零值时用 x-opt-delivery-time 延迟投递（绝对时间戳）
func (m *MQ) Publish(ctx context.Context, queue string, body []byte, deliverAt time.Time) error {
	pub := amqp.Publishing{
		ContentType:  "application/json",
		Body:         body,
		DeliveryMode: amqp.Persistent,
		Headers:      amqp.Table{},
	}
	if !deliverAt.IsZero() {
		pub.Headers["x-opt-delivery-time"] = deliverAt.UnixMilli()
	}
	if err := m.ch.PublishWithContext(ctx, "", queue, false, false, pub); err != nil {
		return err
	}
	// 等发布确认
	select {
	case c := <-m.confirms:
		if !c.Ack {
			return fmt.Errorf("publish not acked for queue %s", queue)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Consume 开始消费，返回投递通道（调用方手动 ack/nack）
func (m *MQ) Consume(queue string) (<-chan amqp.Delivery, error) {
	return m.ch.Consume(queue, "", false, false, false, false, nil)
}

// RetryCount 从消息头读取重试次数（x-death 长度）
func RetryCount(msg amqp.Delivery) int {
	if d, ok := msg.Headers["x-death"]; ok {
		if list, ok := d.([]interface{}); ok {
			return len(list)
		}
	}
	return 0
}

func (m *MQ) Close() {
	if m.ch != nil {
		m.ch.Close()
	}
	if m.conn != nil {
		m.conn.Close()
	}
}
