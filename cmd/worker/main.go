package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/config"
	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/mq"
	"github.com/Koril33/dev-order-service/internal/outbox"
	"github.com/Koril33/dev-order-service/internal/service"
	"github.com/Koril33/dev-order-service/internal/store"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DBURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	rdb := cache.New(cfg.RedisAddr, cfg.RedisPass)
	m, err := mq.New(cfg.RabbitMQURL)
	if err != nil {
		log.Fatalf("mq connect: %v", err)
	}
	defer m.Close()

	svc := service.New(store.NewPostgres(pool), rdb)

	// 1. 发件箱投递：扫描 pending → 发 MQ → 标记 sent（发布确认成功后）
	go func() {
		for {
			outbox.RelayPending(ctx, pool, m)
			time.Sleep(1 * time.Second)
		}
	}()

	// 2. 消费发货队列：PAID → SHIPPED（模拟 2 秒发货耗时）
	shipped, err := m.Consume(mq.QueueShipped)
	if err != nil {
		log.Fatalf("consume shipped: %v", err)
	}
	go func() {
		for msg := range shipped {
			processMsg(ctx, m, msg, func(ctx context.Context, om outbox.Message) error {
				time.Sleep(2 * time.Second)
				return svc.ShipOrder(ctx, om.OrderNo)
			})
		}
	}()

	// 3. 消费超时队列：CREATED → CANCELLED + 回补库存
	timeout, err := m.Consume(mq.QueueTimeout)
	if err != nil {
		log.Fatalf("consume timeout: %v", err)
	}
	go func() {
		for msg := range timeout {
			processMsg(ctx, m, msg, func(ctx context.Context, om outbox.Message) error {
				return svc.CancelOrder(ctx, om.OrderNo, db.CancelSourceTimeout)
			})
		}
	}()

	log.Println("order-worker started")
	select {}
}

// processMsg 处理消息：业务成功才 Ack；失败 Nack 重试；重试超限进死信
func processMsg(ctx context.Context, m *mq.MQ, msg amqp.Delivery, fn func(ctx context.Context, om outbox.Message) error) {
	var om outbox.Message
	if err := json.Unmarshal(msg.Body, &om); err != nil {
		log.Printf("消息格式错误: %v", err)
		_ = msg.Ack(false)
		return
	}
	if err := fn(ctx, om); err != nil {
		log.Printf("处理订单 %s 失败: %v", om.OrderNo, err)
		if mq.RetryCount(msg) >= mq.MaxRetry {
			log.Printf("订单 %s 重试超限，发送到死信队列", om.OrderNo)
			_ = m.Publish(ctx, mq.QueueDLQ, msg.Body, time.Time{})
			_ = msg.Ack(false)
		} else {
			_ = msg.Nack(false, true) // requeue 重试
		}
		return
	}
	_ = msg.Ack(false)
}
