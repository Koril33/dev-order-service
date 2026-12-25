# 测试方案（dev-order-service）

本文档定义订单系统的测试策略、架构改造、用例清单与测试数据管理。目标：**让每个正确性点都有可重复、可回归的自动化测试保证**。

## 一、测试目标与范围

覆盖系统设计的核心正确性，而非追求覆盖率数字：

1. **不超卖**：任何并发下，售出数量 ≤ 库存（含 Redis 库存虚高时 PG 兜底）。
2. **限购**：秒杀商品每人 1 件（含并发抢购、取消后可再买）。
3. **幂等**：重复支付/取消（含并发）只生效一次。
4. **库存不滞留**：超时取消回补库存（含 Redis 扣减成功但 PG 失败时的补偿回滚）。
5. **余额正确**：支付扣费、余额不足拒绝（含并发支付竞争）。
6. **发件箱一致性**：订单与消息原子写入、失败回滚、MQ 恢复补投、重复消费幂等。
7. **权限与参数校验**：消费者不可调后管、不可支付他人订单、非法参数拒绝。

## 二、测试策略（测试奖杯）

```
        ▲  端到端测试（少，真实 MQ 链路）
       ▲▲
      ▲▲▲  集成测试（多，真实 PG/Redis/RabbitMQ）← 核心
     ▲▲▲▲
    ▲▲▲▲▲  单元测试（中，纯逻辑 + mock 故障注入）
   ▲▲▲▲▲▲
  ▲▲▲▲▲▲▲  静态分析（go vet / linter）
```

三层分工：

| 层 | 依赖 | 用途 |
|---|---|---|
| **单元测试** | mock（不碰外部依赖） | 纯逻辑 + **故障注入**（mock PG 失败验证 Redis 补偿） |
| **集成测试** | 真实 PG/Redis/RabbitMQ | SQL 条件更新、Redis 原子操作、事务一致性、并发正确性 |
| **端到端测试** | 真实 MQ 完整链路 | 超时取消走"发件箱→延迟队列→消费"，发件箱失败/补投/幂等 |

- 表驱动（table-driven）+ `t.Run` 子测试，断言结果的每个字段。
- **并发正确性一律 `go test -race`**。

## 三、架构改造（保证可测试性）

`service.Service` 和 `handler.Handler` 都从依赖具体类型改为依赖接口：

```
service.Service
   ├── store.Store 接口（PG 操作）
   │     ├── postgresStore（真实 pgx 实现）—— 集成测试
   │     └── mockStore（mock）—————————— 单元测试 / 故障注入
   └── cache.Cache 接口（Redis 操作）
         ├── redisCache（真实 go-redis 实现）—— 集成测试
         └── mockCache（mock）—————————— 单元测试

handler.Handler
   └── service.OrderService 接口（下单/支付/取消/查询）
         ├── service.Service（真实实现）
         └── mockService（mock）———————— handler 测试（权限/参数校验）
```

- `store.Store` 封装：GetProduct、CreateOrderTx（含发件箱写入）、PayOrderTx、CancelOrderTx、ShipOrder、GetSetting、SetSetting 等。
- `cache.Cache` 封装：GetStock、SetStock、DecrStock、IncrStock、MarkSeckillBought、ClearSeckillBought 等。
- 对外行为不变，仅结构变化。

## 四、测试用例清单

### 4.1 单元测试（mock，不碰外部依赖）

| # | 用例 | 验证点 |
|---|---|---|
| U1 | 余额不足拒绝支付 | 返回 `ErrBalanceInsufficient`，订单状态不变 |
| U2 | 秒杀限购规则 | 重复购买返回 `ErrSeckillLimited` |
| U3 | 金额计算 | `total_price = price × quantity` |
| U4 | 支付超时默认值回退 | settings 不存在时用默认值 |
| U5 | **故障注入：Redis 扣减成功但 PG 事务失败** | mock store 返回错误，断言 Redis 库存补偿 +1、限购标记被清除 |

### 4.2 handler 层测试（httptest + mock service，不碰库）

| # | 用例 | 验证点 |
|---|---|---|
| H1 | 消费者调后管接口 | 访问 `/admin/*` 返回 403 |
| H2 | 后管上架负价格/负库存 | 拒绝，返回参数错误 |
| H3 | 下单数量 0 或负数 | 拒绝，返回参数错误 |
| H4 | 未上架（不存在的）商品下单 | 返回商品不存在错误 |
| H5 | 支付他人订单 | 返回 `ErrOrderNotFound` |

### 4.3 集成测试（真实 PG/Redis/RabbitMQ，集中在 service 包）

| # | 用例 | 前置 | 验证点 |
|---|---|---|---|
| I1 | 下单成功 | 库存 50 商品 | 订单 CREATED + outbox 有记录 + PG 库存 49 + Redis 库存 49 |
| I2 | 库存不足下单失败 | 库存 0 商品 | 返回 `ErrStockInsufficient`，PG/Redis 库存不变 |
| I3 | **并发不超卖**（核心） | 库存 10 | 100 goroutine 抢购，最终售出=10、库存=0 |
| I4 | 支付成功 | CREATED + 余额充足 | CREATED→PAID + 余额扣减 + outbox 有 order.paid |
| I5 | 重复支付幂等（先后） | 已 PAID | 返回 `ErrOrderNotPayable`，余额只扣一次 |
| I6 | 重复支付幂等（并发） | 已 PAID | 并发重复支付，余额只扣一次 |
| I7 | 超时取消回补 | CREATED | CREATED→CANCELLED + 库存 +1 |
| I8 | 重复取消幂等（先后/并发） | 已 CANCELLED | 静默跳过，库存不重复回补 |
| I9 | **支付 vs 取消竞争** | CREATED | 并发下只有一个成功；断言订单状态、余额、库存三者一致；**循环多轮**（如 50 轮） |
| I10 | **并发限购** | 秒杀商品 + 1 用户 | 同一用户 N 并发抢购只成功 1 单 |
| I11 | **取消后可再买** | 已取消秒杀订单 | ClearSeckillBought 生效，可再次下单 |
| I12 | **余额并发支付** | 余额只够 1 单 | 两单并发支付只成功 1 单 |
| I13 | **Redis 库存虚高，PG 兜底** | Redis 库存 > PG 库存 | PG `WHERE stock>0` 兜住，不超卖 |
| I14 | **ShipOrder：未支付不能发货** | CREATED 订单 | 发货不命中（`WHERE status='PAID'`），状态不变 |
| I15 | 发件箱投递 | outbox pending 记录 | RelayPending 后投递 MQ 并标记 sent |

### 4.4 端到端测试（真实 MQ 完整链路）

| # | 用例 | 验证点 |
|---|---|---|
| E1 | **超时取消完整链路**（短延迟，如 1s） | 下单 → 发件箱 → 延迟队列 → 消费 → 订单 CANCELLED + 库存回补 |
| E2 | 发件箱写入失败订单回滚 | PG 事务失败时订单与 outbox 都回滚，无孤儿数据 |
| E3 | MQ 恢复后补投 | RelayPending 失败保持 pending，恢复后重新投递成功 |
| E4 | 重复消费幂等 | 同一消息消费两次，第二次被幂等跳过 |

## 五、测试数据管理（隔离 + 可重复）

### 5.1 环境隔离

| 存储 | 生产 | 测试 |
|---|---|---|
| PostgreSQL | database `app` | database `app_test` |
| Redis | db 0 | db 15 |
| RabbitMQ | vhost `/` | **vhost `test`**（彻底隔离队列/交换机/权限） |

- RabbitMQ 测试 vhost 创建：`rabbitmqctl add_vhost test` + 给 admin 授权；连接 URL `amqp://admin:123456@host:5672/test`。
- 测试通过环境变量指向测试库/vhost，与生产完全隔离。

### 5.2 Fixtures（确定性测试数据）

集成测试用**确定性 fixture**（非随机 seed），以便断言精确值：

- 商品：已知库存（50、10、0）的固定商品，含秒杀商品。
- 用户：已知余额（1000、0、仅够 1 单）的固定用户。
- 用工厂函数生成（`newTestProduct(stock)`, `newTestUser(balance)`）。

### 5.3 清理与重复性

**TestMain（包级一次性 setup）**：连测试库 + 建表 + 建 vhost + 全局清理。

**testify suite 的 SetupTest/TearDownTest（每个测试前后清理）**：

```go
func (s *ServiceTestSuite) SetupTest() {
    // TRUNCATE orders, outbox, products, users, settings RESTART IDENTITY CASCADE
    // Redis FLUSHDB（仅 db15）
    // 清空 test vhost 队列
}
```

清理列表（**含 settings**）：

```
TRUNCATE orders, outbox, products, users, settings RESTART IDENTITY CASCADE
```

完整可重复流程：

1. `go test ./... -race -count=1` 跑测试（仅动测试库/vhost，生产不受影响）
2. 测试全绿
3. 测试库已自动清空（suite TearDown + TestMain 清理）
4. 需要时重跑 `cmd/seed` 恢复生产库随机初始数据
5. 下次测试重复 1-4，结果确定

> `cmd/seed` 是"生产初始化数据"（随机、幂等），测试用"确定性 fixture"，职责分离，不混用。

## 六、多包并行说明

`go test ./...` 默认多包并行，为避免互相清库冲突：

- **集成测试只放 `internal/service` 包**（唯一连测试库的包）。
- handler 层用 `httptest` + mock service（不连库），config/db/cache/mq 等只做单元测试。
- 必要时用 `-p 1` 强制串行。

## 七、工具链

| 工具 | 用途 |
|---|---|
| `testing`（标准库） | 测试基座 |
| `testify`（require/assert/suite） | 断言 + 每测试清理 |
| `-race` | 并发数据竞争检测 |
| `-count=1` | 禁用测试缓存 |
| `go vet` | 静态分析 |

## 八、运行方式

```bash
# 单元测试（无需外部依赖）
go test ./internal/service/ -run Unit -count=1

# 集成测试（连测试库/vhost，环境变量指定）
TEST_DB_URL="postgresql://app:123456@192.168.0.201:5432/app_test?sslmode=disable" \
TEST_REDIS_ADDR="192.168.0.201:6379" \
TEST_REDIS_DB=15 \
TEST_MQ_URL="amqp://admin:123456@192.168.0.202:5672/test" \
go test ./... -race -count=1
```

## 九、实施顺序

1. 架构改造：抽取 `store.Store` + `cache.Cache` + `service.OrderService` 接口（对外行为不变）。
2. 写单元测试（mock + 故障注入）+ handler 测试（httptest + mock）。
3. 写集成测试（真实依赖 + fixtures + 并发）。
4. 写端到端测试（真实 MQ 链路）。
5. 跑 `go test -race -count=1` 全绿。
6. 提交，纳入后续 CI（如需要）。

## 十、测试结果记录（实际执行，2026-12）

| 层 | 用例数 | 结果 |
|---|---|---|
| 单元测试（mock + 故障注入） | 6 | ✅ 全绿 |
| handler 测试（httptest + mock） | 5 | ✅ 全绿 |
| 集成测试（真实依赖 + 并发） | 18 | ✅ 全绿 |
| 端到端测试（真实 MQ 链路） | 2 | ✅ 全绿 |
| **合计** | **31** | ✅ `go test -race -count=1` 无数据竞争 |

关键并发正确性已验证：

- 并发不超卖（100 goroutine 抢 10 件）✅
- 并发限购（同用户并发只成功 1 单）✅
- 并发重复支付（余额只扣一次）✅
- 余额并发支付（只够 1 单时只成功 1 单）✅
- 支付 vs 取消竞争（50 轮，三者一致）✅
- Redis 虚高 PG 兑底不超卖 ✅
- 超时取消真实 MQ 链路 ✅
- 查询方法（ListOrders created_at 非空 / 状态筛选 / ListProducts 分页排序 / GetOrder 详情）✅

## 十一、已发现并修复的问题记录

| # | 问题 | 原因 | 修复 |
|---|---|---|---|
| 1 | 订单列表显示“暂无订单” | `created_at`（timestamptz）Scan 到 Go string 字段失败，每行被静默跳过 | SQL 用 `to_char(created_at,'YYYY-MM-DD HH24:MI:SS')` 转换 |
| 2 | 支付超时被测试残留改为 15 秒 | 手工测试超时取消时改了 settings 未恢复 | 改回 60 秒；后台可动态调整 |
| 3 | Redis 重启后库存缓存丢失，下单报库存不足 | Redis 内存数据不持久（被 kill 重启） | 下单时懒加载：库存键不存在时从 PG 回填 |
| 4 | 8080 端口被 nginx stub_status 占用，order-server 冲突 | nginx-exporter 的 stub_status 用了 8080 | stub_status 改到 8081 |
| 5 | 部署脚本 git pull 报 safe.directory | 目录属主与执行用户不一致 | git 配置 `safe.directory`；clone 后 chown app |
| 6 | Redis RDB 无法持久化（Read-only file system） | Debian redis 默认 `ProtectSystem=strict`，`/data/redis` 不在白名单 | systemd drop-in 加 `ReadWritePaths=/data/redis` |

> 架构改造后新增测试未发现新的业务逻辑 bug，说明核心正确性（防超卖、幂等、竞争、发件箱）符合设计。

## 十二、前端改版后端适配（多明细订单等）测试结果

**改动范围**：多明细订单（order_items）、购物车合并结算、商品管理（编辑/草稿/上下架/库存调整）、秒杀活动（活动价/时间窗口）、后台全站订单（查询/导出）、运营概览、品牌设置、确认收货、取消来源、幂等下单。

### 测试结果

| 层 | 数量 | 状态 |
|---|---|---|
| 单元测试 | 10 | ✅ 全绿 |
| handler 测试 | 5 | ✅ 全绿 |
| 集成测试（真实依赖 + 并发） | 30 | ✅ 全绿 |
| **合计** | **45** | ✅ `-race -count=1` |

### 端到端验证（node1 真实环境）

| 功能 | 结果 |
|---|---|
| 多商品合并结算（items JSON） | ✅ 明细 2×259 + 3×284 = 1370 |
| 支付 → worker 自动发货 → 确认收货 | ✅ CREATED→PAID→SHIPPED→COMPLETED |
| 秒杀数量强制 1 | ✅ quantity=2 拒绝 |
| 秒杀活动价 | ✅ 活动价 ¥49 计费 |
| 秒杀限购 | ✅ 第二次购买拒绝 |
| 幂等下单 | ✅ 相同 idempotency_key 拒绝重复 |
| 后台商品编辑 + 库存调整 | ✅ PG 库存/名称/描述/活动价同步 |
| 后台订单管理 + CSV 导出 | ✅ 多明细正确导出 |
| 运营概览 | ✅ 今日订单/待支付/状态分布渲染 |
| 品牌设置 | ✅ 商城导航显示自定义品牌名 |

### 本次发现并修复的问题

| # | 问题 | 修复 |
|---|---|---|
| 7 | 部署脚本只上传二进制，不更新 web/templates+static，页面仍显示旧前端 | deploy-order.sh 打包上传 web 资源，order-update.sh 解压 |
| 8 | `seckill_price` 为 NULL 时 Scan 到 int 报错 | SQL 用 `COALESCE(seckill_price,0)` |
