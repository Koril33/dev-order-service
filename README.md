# dev-order-service

一个用于演示微服务开发与可观测性的订单系统示例（Go 实现）。

## 技术栈

- **Web**：Go 标准库 `net/http` + `html/template`（服务端渲染，前后端不分离）
- **数据库**：PostgreSQL（`pgx`）
- **缓存**：Redis（`go-redis`）
- **消息队列**：RabbitMQ（`amqp091-go`）
- **可观测性**：Prometheus metrics + OpenTelemetry traces

## 业务模型

简化订单系统闭环：

```
商品列表 → 下单 → 异步发货 → 订单状态流转
```

三个中间件的职责：

| 组件 | 职责 |
|------|------|
| PostgreSQL | 商品、订单持久化（唯一事实来源） |
| Redis | 商品缓存、库存计数、订单状态缓存 |
| RabbitMQ | 下单后异步处理（削峰、解耦） |

## 目录结构（规划）

```
dev-order-service/
├── cmd/server/        # 程序入口
├── internal/
│   ├── config/        # 配置加载（环境变量）
│   ├── db/            # PostgreSQL 连接
│   ├── cache/         # Redis 连接
│   ├── mq/            # RabbitMQ 连接
│   ├── handler/       # HTTP 处理器
│   └── service/       # 业务逻辑
├── web/templates/     # HTML 模板
└── .env.example       # 环境变量模板（不含真实值）
```

## 配置

所有连接信息通过环境变量注入，参考 `.env.example`（真实配置不入库）。

## 状态

开发中，尚未实现。
