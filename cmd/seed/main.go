package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/config"
	"github.com/Koril33/dev-order-service/internal/db"
)

var categories = []string{"电子产品", "图书", "服装", "食品", "家居", "运动"}

func randStr(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

func main() {
	rand.Seed(time.Now().UnixNano())
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DBURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()
	rdb := cache.New(cfg.RedisAddr, cfg.RedisPass)

	// 清空重置（幂等）
	for _, t := range []string{"outbox", "orders", "products", "users"} {
		if _, err := pool.Exec(ctx, "TRUNCATE "+t+" RESTART IDENTITY CASCADE"); err != nil {
			log.Fatalf("truncate %s: %v", t, err)
		}
	}

	// 1. admin 用户
	adminHash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	if _, err := pool.Exec(ctx, "INSERT INTO users(username, password_hash, balance) VALUES($1,$2,100000)", "admin", string(adminHash)); err != nil {
		log.Fatalf("insert admin: %v", err)
	}
	log.Println("已创建 admin 用户")

	// 2. 1000 个普通用户（随机用户名，密码 123456，余额 1000）
	userHash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	batch := "INSERT INTO users(username, password_hash, balance) VALUES"
	var vals []interface{}
	for i := 1; i <= 1000; i++ {
		if i > 1 {
			batch += ","
		}
		batch += fmt.Sprintf("($%d,$%d,$%d)", len(vals)+1, len(vals)+2, len(vals)+3)
		vals = append(vals, "user_"+randStr(6), string(userHash), 1000)
	}
	if _, err := pool.Exec(ctx, batch, vals...); err != nil {
		log.Fatalf("insert users: %v", err)
	}
	log.Println("已创建 1000 个普通用户")

	// 3. 商品：6 品类，每类约 166 个 = 996，再加 4 个凑 1000；其中 10 个秒杀商品
	productHash := "INSERT INTO products(name, category, price, stock, is_seckill) VALUES"
	var pvals []interface{}
	total := 0
	seckillCount := 0
	for _, cat := range categories {
		n := 166
		if cat == "电子产品" {
			n = 170 // 170 + 166*5 = 1000
		}
		for j := 1; j <= n; j++ {
			price := 10 + rand.Intn(991) // 10 ~ 1000 元
			stock := 50 + rand.Intn(451) // 50 ~ 500 件
			isSeckill := false
			if seckillCount < 10 {
				isSeckill = true
				stock = 50
				seckillCount++
			}
			if total > 0 {
				productHash += ","
			}
			productHash += fmt.Sprintf("($%d,$%d,$%d,$%d,$%d)", len(pvals)+1, len(pvals)+2, len(pvals)+3, len(pvals)+4, len(pvals)+5)
			pvals = append(pvals, fmt.Sprintf("%s-%s", cat, randStr(5)), cat, price, stock, isSeckill)
			total++
		}
	}
	if _, err := pool.Exec(ctx, productHash, pvals...); err != nil {
		log.Fatalf("insert products: %v", err)
	}
	log.Printf("已创建 %d 个商品（其中 %d 个秒杀商品）", total, seckillCount)

	// 4. settings 默认支付超时
	if _, err := pool.Exec(ctx,
		"INSERT INTO settings(key, value) VALUES('payment_timeout_seconds', $1) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value",
		fmt.Sprint(cfg.PaymentTimeoutDefault)); err != nil {
		log.Fatalf("insert settings: %v", err)
	}
	log.Printf("支付超时默认 %d 秒", cfg.PaymentTimeoutDefault)

	// 5. Redis 预热库存
	rows, err := pool.Query(ctx, "SELECT id, stock FROM products")
	if err != nil {
		log.Fatalf("query products: %v", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id int64
		var stock int
		if rows.Scan(&id, &stock) == nil {
			if err := rdb.SetStock(ctx, id, stock); err != nil {
				log.Printf("warm stock %d: %v", id, err)
			}
			n++
		}
	}
	log.Printf("Redis 库存预热完成：%d 个商品", n)
	log.Println("seed 完成")
}
