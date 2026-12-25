//go:build integration

package service

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/suite"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/store"
)

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

type IntegrationSuite struct {
	suite.Suite
	pool *pgxpool.Pool
	rdb  *redis.Client // 直接连 db15，用于 FLUSHDB
	svc  *Service
	st   *store.PostgresStore
	c    cache.Cache
}

func (s *IntegrationSuite) SetupSuite() {
	ctx := context.Background()
	dbURL := getenv("TEST_DB_URL", "postgresql://app:123456@192.168.0.201:5432/app_test?sslmode=disable")
	pool, err := db.Connect(ctx, dbURL)
	s.Require().NoError(err)
	s.pool = pool

	redisAddr := getenv("TEST_REDIS_ADDR", "192.168.0.201:6379")
	s.rdb = redis.NewClient(&redis.Options{Addr: redisAddr, Password: "123456", DB: 15})
	s.Require().NoError(s.rdb.Ping(ctx).Err())

	s.c = cache.NewWithDB(redisAddr, "123456", 15)
	s.st = store.NewPostgres(pool)
	s.svc = New(s.st, s.c)
}

func (s *IntegrationSuite) TearDownSuite() {
	s.pool.Close()
	s.rdb.Close()
}

func (s *IntegrationSuite) SetupTest() {
	ctx := context.Background()
	_, err := s.pool.Exec(ctx, "TRUNCATE orders, outbox, products, users, settings RESTART IDENTITY CASCADE")
	s.Require().NoError(err)
	s.Require().NoError(s.rdb.FlushDB(ctx).Err())
}

// ---- fixtures ----

func (s *IntegrationSuite) newTestProduct(stock int, isSeckill bool) int64 {
	ctx := context.Background()
	var id int64
	err := s.pool.QueryRow(ctx,
		"INSERT INTO products(name, category, price, stock, is_seckill) VALUES('test-product','test',100,$1,$2) RETURNING id",
		stock, isSeckill).Scan(&id)
	s.Require().NoError(err)
	s.Require().NoError(s.c.SetStock(ctx, id, stock)) // 预热 Redis 库存
	return id
}

func (s *IntegrationSuite) newTestUser(balance int) int64 {
	ctx := context.Background()
	var id int64
	err := s.pool.QueryRow(ctx,
		"INSERT INTO users(username, password_hash, balance) VALUES('u_'||gen_random_uuid(),'x',$1) RETURNING id",
		balance).Scan(&id)
	s.Require().NoError(err)
	return id
}

func (s *IntegrationSuite) productStock(productID int64) int {
	ctx := context.Background()
	var stock int
	err := s.pool.QueryRow(ctx, "SELECT stock FROM products WHERE id=$1", productID).Scan(&stock)
	s.Require().NoError(err)
	return stock
}

func (s *IntegrationSuite) orderStatus(orderNo string) string {
	ctx := context.Background()
	var status string
	err := s.pool.QueryRow(ctx, "SELECT status FROM orders WHERE order_no=$1", orderNo).Scan(&status)
	s.Require().NoError(err)
	return status
}

func (s *IntegrationSuite) userBalance(userID int64) int {
	ctx := context.Background()
	var balance int
	err := s.pool.QueryRow(ctx, "SELECT balance FROM users WHERE id=$1", userID).Scan(&balance)
	s.Require().NoError(err)
	return balance
}

func TestIntegration(t *testing.T) {
	suite.Run(t, new(IntegrationSuite))
}
