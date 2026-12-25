# 测试方案（dev-order-service）

本文档定义订单系统的测试策略、架构改造、用例清单与测试数据管理。目标：**让每个正确性点都有可重复、可回归的自动化测试保证**。

## 一、测试目标与范围

覆盖系统设计的核心正确性，而非追求覆盖率数字：

1. **不超卖**：任何并发下，售出数量 ≤ 库存。
2. **限购**：秒杀商品每人 1 件。
3. **幂等**：重复支付/取消只生效一次。
4. **库存不滞留**：超时取消回补库存。
5. **余额正确**：支付扣费、余额不足拒绝。
6. **发件箱一致性**：订单与消息原子写入。

## 二、测试策略（测试奖杯）

```
        ▲  端到端测试（少，手工/压测）
       ▲▲
      ▲▲▲  集成测试（多，真实依赖）← 核心
     ▲▲▲▲
    ▲▲▲▲▲  单元测试（中，纯逻辑/mock）
   ▲▲▲▲▲▲
  ▲▲▲▲▲▲▲  静态分析（go vet / linter）
```

- **集成测试为主**：连真实 PG/Redis/RabbitMQ，因为核心正确性依赖真实的 SQL 条件更新和 Redis 原子操作，mock 覆盖不到。
- **单元测试为辅**：覆盖不依赖外部存储的纯逻辑（金额计算、状态机判断、限购规则）。
- 一律用表驱动（table-driven）+ `t.Run` 子测试，断言结果的每个字段。

## 三、架构改造（保证可测试性）

`service.Service` 从依赖具体类型改为依赖接口：

```
service.Service
   ├── store.Store 接口（PG 操作）
   │     ├── postgresStore（真实 pgx 实现）—— 集成测试
   │     └── mockStore（mock）—————————— 单元测试
   └── cache.Cache 接口（Redis 操作）
         ├── redisCache（真实 go-redis 实现）—— 集成测试
         └── mockCache（mock）—————————— 单元测试
```

- `store.Store` 封装：GetProduct、CreateOrderTx（含发件箱写入）、PayOrderTx、CancelOrderTx、ShipOrder、GetSetting、SetSetting 等。
- `cache.Cache` 封装：GetStock、SetStock、DecrStock、IncrStock、MarkSeckillBought、ClearSeckillBought 等。
- 对外行为不变，仅结构变化。

## 四、测试用例清单

### 4.1 单元测试（mock，不碰外部依赖）

| 用例 | 验证点 |
|---|---|
| 余额不足拒绝支付 | 返回 `ErrBalanceInsufficient`，订单状态不变 |
| 秒杀限购规则 | 重复购买返回 `ErrSeckillLimited` |
| 金额计算 | `total_price = price × quantity` |
| 支付超时读取默认值 | settings 不存在时回退默认值 |

### 4.2 集成测试（真实 PG/Redis/RabbitMQ）

| 用例 | 前置 | 验证点 |
|---|---|---|
| 下单成功 | 库存 50 的商品 | 订单 CREATED + outbox 有记录 + PG 库存 49 + Redis 库存 49 |
| 库存不足下单失败 | 库存 0 的商品 | 返回 `ErrStockInsufficient`，PG/Redis 库存不变 |
| **并发不超卖**（核心） | 库存 10 | 100 goroutine 抢购，最终售出=10、库存=0，无超卖 |
| 支付成功 | CREATED 订单 + 余额充足 | CREATED→PAID + 余额扣减 + outbox 有 order.paid |
| 重复支付（幂等） | 已 PAID 订单 | 返回 `ErrOrderNotPayable`，余额只扣一次 |
| 超时取消回补 | CREATED 订单 | CREATED→CANCELLED + 库存 +1 |
| 重复取消（幂等） | 已 CANCELLED 订单 | 静默跳过，库存不重复回补 |
| 支付与取消竞争 | CREATED 订单 | 并发下只有一个成功（`WHERE status='CREATED'` 保证） |
| 发件箱投递 | outbox pending 记录 | RelayPending 后投递到 MQ 并标记 sent |

## 五、测试数据管理（隔离 + 可重复）

### 5.1 环境隔离

| 存储 | 生产 | 测试 |
|---|---|---|
| PostgreSQL | database `app` | database `app_test` |
| Redis | db 0 | db 15 |
| RabbitMQ | 队列 `order.shipped` / `order.timeout` | 队列 `test_order.shipped` / `test_order.timeout` |

测试通过环境变量指向测试库/队列，与生产完全隔离。

### 5.2 Fixtures（确定性测试数据）

集成测试用**确定性 fixture**（非随机 seed），以便断言精确值：

- 商品：已知库存（如 50、10、0）的固定商品，含秒杀商品。
- 用户：已知余额（如 1000、0）的固定用户。

用工厂函数生成（`newTestProduct(stock)`, `newTestUser(balance)`），形状与断言一致。

### 5.3 清理与重复性

```
TestMain:
  1. 连测试库 app_test + Redis db15 + RabbitMQ test_ 队列
  2. 跑迁移建表
  3. 每个测试前：TRUNCATE orders, outbox, products, users RESTART IDENTITY CASCADE
  4. 每个测试后：TRUNCATE + Redis FLUSHDB + 清空测试队列
  5. 全部结束：清空测试库
```

完整可重复流程：

1. `go test ./... -race -count=1` 跑测试（仅动测试库，生产不受影响）
2. 测试全绿
3. 测试库已自动清空（TRUNCATE + FLUSHDB）
4. 需要时重跑 `cmd/seed` 恢复生产库随机初始数据
5. 下次测试重复 1-4，结果确定

> 注意：`cmd/seed` 是"生产初始化数据"（随机、幂等），测试用"确定性 fixture"，二者职责分离，不要混用。

## 六、工具链

| 工具 | 用途 |
|---|---|
| `testing`（标准库） | 测试基座 |
| `testify`（require/assert） | 断言 |
| `-race` | 并发数据竞争检测 |
| `-count=1` | 禁用测试缓存，确保真实执行 |
| `go vet` | 静态分析 |

## 七、运行方式

```bash
# 单元测试（无需外部依赖）
go test ./internal/service/ -run Unit -count=1

# 集成测试（需连测试库，通过环境变量指定）
TEST_DB_URL="postgresql://app:123456@192.168.0.201:5432/app_test?sslmode=disable" \
TEST_REDIS_ADDR="192.168.0.201:6379" \
TEST_REDIS_DB=15 \
TEST_MQ_URL="amqp://admin:123456@192.168.0.202:5672/" \
go test ./... -race -count=1
```

## 八、实施顺序

1. 架构改造：抽取 `store.Store` + `cache.Cache` 接口（对外行为不变）。
2. 写单元测试（mock）。
3. 写集成测试（真实依赖 + fixtures）。
4. 跑 `go test -race` 全绿。
5. 提交，纳入后续 CI（如需要）。
