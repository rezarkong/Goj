# gin_gorm_oj

## 快速开始

1. 复制配置文件：

```bash
cp .env.example .env
```

2. 启动 API 服务：

```bash
go run ./cmd/api
```

3. 启动判题 Worker：

```bash
go run ./cmd/judge-worker
```

4. 启动 Outbox Worker：

```bash
go run ./cmd/outbox-worker
```

## 核心接口

- `POST /submit` 提交代码（异步判题 + 幂等）
- `GET /submit/details?identity=...` 查询提交详情（本人或管理员）
- `GET /submit/list` 查询提交列表（支持 `cursor=<unix_ms>|<identity>`）
- `GET /problem/list` 查询题目列表（支持 `cursor=<unix_ms>|<identity>`）
- `GET /metrics/queue` 查询队列积压指标（管理员）
- `GET /metrics/app` 查询应用运行指标（管理员）
- `GET /metrics/prometheus` 导出 Prometheus 指标（管理员）

## 可靠性与并发特性

- 基于 Redis 的路由级限流（登录 / 发送验证码 / 提交）
- 基于 `Idempotency-Key` 的提交幂等
- Redis Stream 消费组与超时任务回收（`XAUTOCLAIM`）
- 判题失败重试与死信队列（DLQ）
- 基于 Transactional Outbox 保证提交入队一致性
- Outbox 历史事件定期清理

## 判题执行模式

- `JUDGE_SANDBOX_MODE=process`（默认）：受限执行模式，提供进程级资源限制（`ulimit + timeout`），不等同于强隔离沙箱
- `JUDGE_SANDBOX_MODE=docker`：容器化执行（`docker run --network none ...`）

## 集成测试

1. 启动依赖：

```bash
docker compose -f docker-compose.integration.yml up -d
```

2. 导出环境变量并运行集成测试：

```bash
export RUN_INTEGRATION=1
export MYSQL_DSN='app:app@tcp(127.0.0.1:33067)/gin_gorm_oj?charset=utf8mb4&parseTime=True&loc=Local'
export REDIS_ADDR='127.0.0.1:6380'
go test -tags=integration ./test -run TestIntegrationDependenciesHealth -v
```

## 压力测试

1. 确保 Redis 可用（默认 `127.0.0.1:6379`，或自行设置 `REDIS_ADDR`）。
2. 运行压力测试：

```bash
export RUN_STRESS=1
go test -tags=stress ./test -run Stress -v
```

可选调优环境变量：

- `STRESS_QUEUE_WORKERS`, `STRESS_QUEUE_PER_WORKER`
- `STRESS_RL_LIMIT`, `STRESS_RL_WORKERS`, `STRESS_RL_PER_WORKER`
- `JUDGE_CONSUMER_CONCURRENCY`, `JUDGE_PROBLEM_CACHE_TTL_SEC`, `JUDGE_PROBLEM_CACHE_MAX`
- `OUTBOX_PUBLISH_WORKERS`

## 说明

- 在 `GIN_MODE=release` 下，必须显式配置 `JWT_SECRET`、`MYSQL_DSN` 和 `REDIS_ADDR`。
- 首次建表时至少执行一次 `DB_AUTO_MIGRATE=true`，用于创建 `outbox_event` 等表结构。
- 邮件默认使用 QQ SMTP（`smtp.qq.com:465`）；需要配置 `SMTP_USER/SMTP_PASS`（授权码），如使用其他服务商可覆盖 `SMTP_HOST/SMTP_PORT`。
- 提交采用异步判题：需要同时运行 `go run ./cmd/outbox-worker` 和 `go run ./cmd/judge-worker` 才会实际处理任务。
- `JUDGE_KEEP_FILES=false`（默认）会在判题后删除沙箱文件；如果需要排查问题，可设置 `JUDGE_KEEP_FILES=true` 保留生成文件。
- 提交的源代码会持久化到 `./code/<submit_id>/main.<ext>`；数据库字段 `submit_basic.path` 会记录该路径。
- 提交语言 `type`：`1=C`、`2=C++`、`3=Java`、`4=Python`、`5=C#`、`6=Golang`、`7=PHP`、`8=Rust`（默认 `6`）。

## TODO
比赛 / 题组 / Rating / 聊天 / 题单
