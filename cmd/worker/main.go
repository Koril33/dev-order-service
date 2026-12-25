package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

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

	// 1. 发件箱投递：扫描 pending → 发 MQ → 标记 sent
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
			var om outbox.Message
			if err := json.Unmarshal(msg.Body, &om); err != nil {
				_ = msg.Ack(false)
				continue
			}
			time.Sleep(2 * time.Second)
			if err := svc.ShipOrder(ctx, om.OrderNo); err != nil {
				log.Printf("ship order %s: %v", om.OrderNo, err)
			}
			_ = msg.Ack(false)
		}
	}()

	// 3. 消费超时队列：CREATED → CANCELLED + 回补库存（延迟消息到期）
	timeout, err := m.Consume(mq.QueueTimeout)
	if err != nil {
		log.Fatalf("consume timeout: %v", err)
	}
	go func() {
		for msg := range timeout {
			var om outbox.Message
			if err := json.Unmarshal(msg.Body, &om); err != nil {
				_ = msg.Ack(false)
				continue
			}
			if err := svc.CancelOrder(ctx, om.OrderNo); err != nil {
				log.Printf("cancel order %s: %v", om.OrderNo, err)
			}
			_ = msg.Ack(false)
		}
	}()

	log.Println("order-worker started")
	select {}
}
