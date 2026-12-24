package outbox

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/mq"
)

// Message 发件箱消息载荷
type Message struct {
	OrderNo        string `json:"order_no"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

// Add 在同一事务里写发件箱记录（与业务数据原子提交）
func Add(ctx context.Context, tx pgx.Tx, eventType string, msg Message) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(event_type, payload) VALUES($1,$2)", eventType, string(b))
	return err
}

// RelayPending 扫描 pending 记录投递到 MQ，成功后标记 sent（at-least-once，靠消费者幂等兜底）
func RelayPending(ctx context.Context, pool *pgxpool.Pool, m *mq.MQ) {
	rows, err := pool.Query(ctx, "SELECT id, event_type, payload FROM outbox WHERE status='pending' ORDER BY id LIMIT 100")
	if err != nil {
		log.Printf("outbox query: %v", err)
		return
	}
	defer rows.Close()

	type rec struct {
		id        int64
		eventType string
		payload   string
	}
	var recs []rec
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.id, &r.eventType, &r.payload); err != nil {
			log.Printf("outbox scan: %v", err)
			return
		}
		recs = append(recs, r)
	}

	for _, r := range recs {
		var msg Message
		if err := json.Unmarshal([]byte(r.payload), &msg); err != nil {
			log.Printf("outbox payload parse: %v", err)
			continue
		}
		queue, delay := route(r.eventType, msg)
		if queue == "" {
			log.Printf("outbox unknown event type: %s", r.eventType)
			_, _ = pool.Exec(ctx, "UPDATE outbox SET status='sent' WHERE id=$1", r.id)
			continue
		}
		if err := m.Publish(ctx, queue, []byte(r.payload), delay); err != nil {
			log.Printf("outbox publish %s: %v", r.eventType, err)
			continue // 保持 pending，下次重试
		}
		if _, err := pool.Exec(ctx, "UPDATE outbox SET status='sent' WHERE id=$1", r.id); err != nil {
			log.Printf("outbox mark sent: %v", err)
		}
	}
}

func route(eventType string, msg Message) (string, time.Duration) {
	switch eventType {
	case db.EventOrderCreated:
		return mq.QueueTimeout, time.Duration(msg.TimeoutSeconds) * time.Second
	case db.EventOrderPaid:
		return mq.QueueShipped, 0
	default:
		return "", 0
	}
}
