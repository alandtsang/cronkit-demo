# 演示验收

|任务|行为|
|---|---|
|heartbeat|每分钟执行，记录实例|
|data_sync|每两分钟模拟同步 3 秒|
|daily_report|上海时区每日 9 点，模拟报表|
|retry_demo|恢复后手动触发，失败并重试，最多 3 次尝试|
|timeout_demo|恢复后触发，5 秒超时|
|panic_demo|恢复后触发，验证 panic 隔离|
|long_running|恢复后触发，60 秒运行超过 30 秒租约 TTL|
|parallel_demo|恢复后触发两次，允许并行|

在 Jobs 恢复异常任务后再 Trigger。查看 Executions 的 Trigger ID、状态及实例。两个不同 key 的 long_running 请求在持锁期间竞争时应有一个 skipped；同 key 应返回同一 Trigger ID。暂停不终止运行中的任务。修改 heartbeat 表达式后观察两个实例同步；重启后配置应保留。

故障演练：先确认长任务执行所在实例，再 kill 对应容器（docker compose kill -s SIGKILL app-1 或 app-2），观察租约过期后 lost；恢复容器。自动重启可能缩短离线观察窗口。Redis 停止后，依赖锁的任务不得无锁进入 Handler；Allow 任务不使用任务互斥锁。恢复 Redis 后观察后续执行。不要将这些演练视为生产故障转移认证。

角色：viewer 写入应 403，operator 修改配置应 403，admin 可读审计。写入缺失或错误 Origin 应 403。Dashboard 为采样统计，审计 accepted 表示请求被接受而非业务成功。

## Redis 停止期间的日志验证

在一个终端观察业务 Handler 日志：

```sh
docker compose logs -f app-1 app-2 | grep --line-buffered 'event=handler_'
```

先下发 heartbeat，确认出现 `event=handler_start` 与 `event=handler_success`。再停止 Redis：

```sh
docker compose stop redis
```

使用新的 Idempotency-Key 再次下发 heartbeat。HTTP 202 只表示进入持久化队列；Redis 不可用时，Forbid 任务**不能**出现本次对应的 `handler_start` 日志。对照运行 Allow 的 parallel_demo，确认 Worker 并未整体停摆。测试长任务时，先让 long_running 开始，然后停止 Redis，应在租约续期失败后出现 `event=handler_cancelled`。取消原因也可能来自 shutdown，需结合故障时间和 Executor 日志交叉判断。

```sh
docker compose start redis
```

日志是单节点的业务观测信号，无法代替 Trigger ID / Execution 记录关联验证；现有业务日志未包含 Trigger ID。
