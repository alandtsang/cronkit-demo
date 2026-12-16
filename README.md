# CronKit Demo

独立参考应用，v0.2.0 依赖已发布的 [CronKit v0.4.0](https://github.com/alandtsang/cronkit/releases/tag/v0.4.0)，不使用 replace，不需要 Node.js。双 Go 实例共享 MySQL 和 Redis，Nginx 仅绑定本机端口。业务任务为模拟任务。

## 快速启动

正式版本：[CronKit Demo v0.2.0](https://github.com/alandtsang/cronkit-demo/releases/tag/v0.2.0)。从指定版本构建：

```sh
git clone --branch v0.2.0 https://github.com/alandtsang/cronkit-demo.git
cd cronkit-demo
```

需要 Docker Engine / Docker Desktop 与 Compose v2。首次构建需要访问 Go module proxy 和镜像仓库。

```sh
cp .env.example .env
# 修改本地演示密码（使用字母、数字、连字符，避免 DSN/shell 特殊字符）
docker compose up -d --build
docker compose logs -f app-1 app-2
```

访问 http://localhost:8080/cron/ （不要换成 127.0.0.1，否则写操作 Origin 不匹配）。浏览器 Basic Auth 用户为 admin、operator、viewer，密码取自 .env。切换角色可使用不同浏览器配置文件。仅用于本机演示，不用于公网；生产需要 TLS、正式认证和完整安全验证。

## 本地开发

```sh
go mod tidy
go vet ./...
go test -race ./...
go build ./cmd/demo
```

`go.mod` 和 `go.sum` 固定 SDK 正式版本及模块校验值；CI 要求 `go mod tidy` 不产生差异。Dockerfile 在构建时下载依赖并 tidy。v0.2.0 已通过独立功能、分布式及故障恢复验收，详见 [发布签核](docs/release-v0.2.0.md)；生产场景仍需独立验收。

## 项目定位与架构

本仓库是 CronKit SDK 的独立集成参考和验收环境，而非独立调度服务产品。应用注册 Go Handler，SDK 负责调度、持久化队列、执行和管理界面。

```text
Browser / API -> Nginx -> App-1 / App-2
                           |       |
                           +-------+--> MySQL (jobs, triggers, executions, instances)
                           +-------+--> Redis (distributed job leases)
```

角色：viewer 只读，operator 可手动触发和暂停/恢复，admin 可修改配置。默认模拟任务包括 heartbeat、data_sync、daily_report、retry_demo、timeout_demo、panic_demo、long_running、parallel_demo。后五个默认暂停。可在管理界面恢复后手动触发。

详见 [架构](docs/architecture.md) 和 [已知限制](docs/known-limitations.md)。

## 验收

```sh
bash scripts/smoke-test.sh
bash scripts/fault-test.sh
```

Smoke 需要 curl、Python 3、Bash，假定初始任务配置未修改。故障脚本是人工观察演练，不是自动化断言。详见 [docs/scenarios.md](docs/scenarios.md)。

完整验收按需运行，不要并行执行或对生产环境执行：

| 类型 | 指南 |
|---|---|
| 功能 | [Functional](docs/functional-acceptance.md) |
| 分布式 | [Distributed](docs/distributed-acceptance.md) |
| 故障 | [Fault](docs/fault-acceptance.md) |
| 性能 | [Performance](docs/performance.md) |
| 稳定性 | [Stability](docs/stability-acceptance.md) |

[验收总报告](docs/acceptance-summary.md) · [SDK 优化路线](docs/sdk-v0.4-backlog.md) · [CHANGELOG](CHANGELOG.md) · [v0.2.0 发布签核](docs/release-v0.2.0.md) · [v0.1.0 历史发布准备](docs/release-v0.1.0.md)

## 停止

`docker compose down` 保留数据；`docker compose down -v` 删除全部演示数据库数据，仅在确认不需要历史时执行。

## 设计限制

独立 migrate 服务先完成迁移；实例 ID 每次启动随机生成。持久化任务配置优先于代码默认值。异常任务默认暂停，年度调度减少恢复后自动触发的干扰。Redis 锁不提供 exactly-once 或故障转移保证。健康接口仅表示 HTTP 进程存活。前端使用 CronKit 自带 UI；真实浏览器行为尚未验证。

Handler 日志包含 `event=handler_start`、`event=handler_success` 和 `event=handler_cancelled`，便于 Redis 锁故障演练。
