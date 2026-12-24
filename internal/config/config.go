package config

import (
	"os"
	"strconv"
)

// Config 应用配置，全部通过环境变量注入（真实值不入库）
type Config struct {
	ServerAddr  string
	DBURL       string
	RedisAddr   string
	RedisPass   string
	RabbitMQURL string
	SessionKey  string
	// PaymentTimeoutDefault 是 seed 写入 settings 的默认值（秒），运行期以 settings 表为准
	PaymentTimeoutDefault int
}

func Load() *Config {
	return &Config{
		ServerAddr:            getenv("SERVER_ADDR", ":8080"),
		DBURL:                 getenv("DATABASE_URL", "postgresql://app:123456@localhost:5432/app?sslmode=disable"),
		RedisAddr:             getenv("REDIS_ADDR", "localhost:6379"),
		RedisPass:             getenv("REDIS_PASSWORD", "123456"),
		RabbitMQURL:           getenv("RABBITMQ_URL", "amqp://admin:123456@localhost:5672/"),
		SessionKey:            getenv("SESSION_SECRET", "dev-secret-change-me"),
		PaymentTimeoutDefault: getenvInt("PAYMENT_TIMEOUT_SECONDS", 60),
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
