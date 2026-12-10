# CronKit Demo

独立参考应用，依赖已发布的 [CronKit v0.3.0](https://github.com/alandtsang/cronkit/releases/tag/v0.3.0)，不使用 replace，不需要 Node.js。双 Go 实例共享 MySQL 和 Redis，Nginx 仅绑定本机端口。业务任务为模拟任务。

## 快速启动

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

首次 tidy 生成 go.sum。已提交由 GitHub Actions `go mod tidy` 生成的 go.sum；如本地执行 tidy 产生 go.mod 或 go.sum 的变更，请一并提交。项目已通过 GitHub Actions 的 Go 编译、竞态测试及容器 Smoke Test；生产场景仍需独立验收。Dockerfile 在构建时下载依赖并 tidy。

## 验收

```sh
bash scripts/smoke-test.sh
bash scripts/fault-test.sh
```

Smoke 需要 curl、Python 3、Bash，假定初始任务配置未修改。故障脚本是人工观察演练，不是自动化断言。详见 [docs/scenarios.md](docs/scenarios.md)。

## 停止

`docker compose down` 保留数据；`docker compose down -v` 删除全部演示数据库数据，仅在确认不需要历史时执行。

## 设计限制

独立 migrate 服务先完成迁移；实例 ID 每次启动随机生成。持久化任务配置优先于代码默认值。异常任务默认暂停，年度调度减少恢复后自动触发的干扰。Redis 锁不提供 exactly-once 或故障转移保证。健康接口仅表示 HTTP 进程存活。前端使用 CronKit 自带 UI；真实浏览器行为尚未验证。

Handler 日志包含 `event=handler_start`、`event=handler_success` 和 `event=handler_cancelled`，便于 Redis 锁故障演练。
