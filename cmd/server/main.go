package main

import (
	"context"
	"log"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"github.com/Koril33/dev-order-service/internal/cache"
	"github.com/Koril33/dev-order-service/internal/config"
	"github.com/Koril33/dev-order-service/internal/db"
	"github.com/Koril33/dev-order-service/internal/handler"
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
	if err := rdb.Ping(ctx); err != nil {
		log.Fatalf("redis connect: %v", err)
	}

	svc := service.New(store.NewPostgres(pool), rdb)

	store := cookie.NewStore([]byte(cfg.SessionKey))

	r := gin.Default()
	r.Use(sessions.Sessions("session", store))

	h := handler.New(svc)
	h.Register(r)

	log.Printf("order-server listening on %s", cfg.ServerAddr)
	if err := r.Run(cfg.ServerAddr); err != nil {
		log.Fatalf("server run: %v", err)
	}
}
