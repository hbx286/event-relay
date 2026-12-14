# EventRelay Day 5 可靠性审查报告

审查基准：`05ad0ff3cf1d669f98d121d122c81af818ce47f2`（`main`）。审查日期：2026-12-10。第一轮只新增测试与 `scripts/check_consistency.sql`；正式业务代码、DDL、依赖及已有未跟踪文件 `ROADMAP.md` 均未改动。

## 结论与分级

本轮未确认 P0 问题。P1 问题均有实际故障注入或集成测试复现；P2/P3 中的条件性风险和接口语义问题已明确标注。

| 级别 | 位置 | 触发条件与证据 | 实际影响 | 最小修复建议 |
| --- | --- | --- | --- | --- |
| P1 | `internal/worker/delivery.go:248-264`、`internal/worker/outcome.go:81` | Claim 后注入一次 EventRepository 查询错误；`TestTransientEventLookupFailure` 观察到 `FAILED` | 临时数据库错误使尚未发送的任务永久失败 | 区分永久数据缺失与临时查询错误；后者进入可重试状态并保留明确的 Attempt 原因 |
| P1 | `internal/repository/delivery.go:262` | 将旧版 `PROCESSING` 任务的 `lease_until` 置空；`RecoverExpired` 查不到，集成测试失败 | 遗留任务持续停滞 | 先确定旧数据的安全宽限期，再以 `updated_at` 等可审计条件回收；防止新 Claim 产生空租约 |
| P1 | `internal/repository/delivery.go:247-349` | 同一恢复批次中删掉一条任务的 Attempt；健康任务更新被整笔事务回滚，集成测试失败 | 异常记录排在批次前面时，健康过期任务持续不能恢复 | 对单条记录使用 savepoint 或独立事务，记录并隔离坏记录，继续回收健康任务 |
| P1 | `internal/worker/delivery.go:308-312`、`internal/webhook/client.go:121-126` | 超时与连接中断端到端日志实际包含原始 HTTP URL 和错误字符串 | 若 endpoint 含敏感查询参数，日志可能泄露该参数 | 日志只记录安全错误类别、delivery ID、耗时与 HTTP 状态；持久化继续使用 `SafeErrorMessage` |
| P1 | `internal/worker/delivery.go:388`、`internal/worker/outcome.go:74-79` | 优雅停机超时取消在途 HTTP；Attempt 实际为 `FAILED`，预期 `UNKNOWN`，端到端断言失败 | 结果不确定的请求被记录为确定失败，并可能按传输失败重试 | 在错误分类中优先识别主动取消；定义取消后的 Attempt/Delivery 转换，再保存结果 |
| P2 | `internal/model/delivery.go:52-59` | 25 种转换组合测试显示 `FAILED→PROCESSING` 被允许、`RETRYING→PROCESSING` 被拒绝 | 状态转换辅助方法不符合投递生命周期；当前 Claim 由独立 SQL 限制，未证明这两个错误已造成运行时错误 | 修正转换表，并保留 25 组合表驱动测试 |
| P2 | `internal/worker/pool.go:109-126` | Stop 关闭 jobs 后再次 Submit，测试捕获 `send on closed channel` panic | 外部并发调用方可能崩溃 | 在同一锁保护下维护停止状态及提交行为；Stop 后返回显式错误 |
| P2 | `internal/repository/delivery.go:38-63,65-125`、`internal/repository/event.go:17-29` | ListReady、Claim、Event 查询沿用调用方 Context，没有独立期限；数据库暂停 5.5 秒时，恢复扫描超时后 ListReady 仍等到数据库恢复才继续 | 数据库长时间无响应时单次扫描或任务领取可能长期占用 goroutine | 为各数据库操作设独立、可配置的短超时，并确保不长于任务生命周期；观察超时频率 |
| P2 | `internal/webhook/client.go:133-155`、`internal/worker/outcome.go:53-67` | 200 响应体超限时 Send 返回错误，Worker 日志称请求失败，却将 Delivery 记为 `SUCCESS`；端到端观察已确认 | 日志与最终状态矛盾；是否以 2xx 为准属于接口契约选择，不能直接认定成功状态错误 | 明确 2xx 且响应读取失败的业务语义；让 Send、分类、日志、Attempt 保持一致 |
| P2 | `migrations/ddl.sql:78`、`internal/repository/delivery.go:450-482` | 直接构造跨应用 replay 并调用 Repository，数据库接受；API 重放与跨应用查询测试均通过隔离断言 | 直接 Repository 调用或未来代码缺陷可写入跨应用关联；当前 API 路径未发现越权 | 若要求数据库层保证隔离，评估复合外键 `(application_id,replay_of_id)`；变更 Schema 前先确认约束目标 |
| P2（条件性） | `internal/repository/delivery.go:51,83,262,302` | ListReady 使用应用 `time.Now()`，Claim/Recover 使用 PostgreSQL `NOW()` / `clock_timestamp()`；本机未制造真实时钟偏移 | 应用与数据库机器时钟漂移时，扫描与 Claim 对到期时间可能判断不一致 | 统一调度资格的时钟来源；先用偏移环境测试具体影响，再确定改动 |
| P3 | `internal/worker/retry.go:44-53`、`internal/worker/outcome.go:48-84` | `ShouldRetry` 对任意非 nil 错误返回 true，`classifyResult` 对配置错误和取消返回 false；单元测试失败。当前调用链未使用 `ShouldRetry` | 维护时容易误用，形成不同重试行为 | 删除未使用分支或统一到一个分类入口 |
| P3 | `examples/receiver/main.go:47-49` | `{`、`null`、`not json` 的 `saveRecord` 实际返回 nil；测试失败 | 示例 Receiver 接受非法 JSON | 返回明确的新错误，而非此前已经为 nil 的 `err` |
| P3（语义待定） | `internal/handler/delivery.go:76-77,241`、`internal/dto/delivery.go:15-16` | 同一已尝试任务详情返回首次和最近尝试时间，事件的投递列表对应字段为 null；端到端已观察 | 同名字段在详情与列表中的含义不一致，客户端可能将 null 误解为尚未尝试 | 明确列表是否承诺这两个字段；若不承诺，使用专用列表 DTO 或文档说明；若承诺，批量聚合避免 N+1 查询 |

## 验证结果

新增测试：`internal/model/delivery_test.go`、`internal/worker/retry_test.go`、`internal/worker/pool_test.go`、`internal/webhook/client_test.go`、`internal/repository/delivery_integration_test.go`、`internal/worker/e2e_test.go`、`examples/receiver/main_test.go`。新增一致性检查：`scripts/check_consistency.sql`。

| 命令 | 真实结果 |
| --- | --- |
| `go build ./...`（`GOCACHE=/tmp/eventrelay-go-cache`） | 退出码 0；Go 模块统计缓存有只读文件系统警告 |
| `go vet ./...` | 退出码 0 |
| `go test ./... -count=1` | 退出码 1；Receiver JSON、状态转换、Pool 停止后提交、取消分类和 `ShouldRetry` 一致性断言失败；未设置测试库环境变量时数据库测试跳过 |
| `go test ./... -race -count=1` | 退出码 1；同一批断言失败，不能宣称全套 race 通过 |
| `TestRepositoryIntegration`，真实 PostgreSQL 17 + `migrations/ddl.sql` | 11 个子场景中 9 个通过、2 个失败：空租约遗留任务与异常 Attempt 阻塞批次；Claim/Finish 回滚、过期租约、旧 token、并发恢复与重放均执行 |
| `TestDeliveryWorkerEndToEnd`、`TestTransientEventLookupFailure` | 端到端 HTTP 200/400/429/503、前两次 503 后成功、超时、超长响应、连接中断、两 Worker、并发同/异 Key 重放、跨应用 API 隔离与重试期间正常任务均执行；主动取消与临时 Event 查询失败两项断言失败 |
| `TestWorkerProcessKillAndRestart` | 退出码 0；真实杀死子进程后重启，第 2 次 Attempt 成功，第 1 次为 `UNKNOWN` |
| `TestPostgresTemporaryOutageAndRecovery` | 退出码 0；专用容器暂停 5.5 秒，恢复查询超时，恢复数据库后任务成功；临时容器已停止并自动清理 |
| `scripts/check_consistency.sql` | Repository、端到端、数据库故障三个独立测试库各返回 0 条违规记录，退出码均为 0 |

业务错误的端到端断言同时核对 HTTP 状态码和 JSON `code`：未认证 `401/40100`、无效 Key `400/40000`、跨应用查询或重放 `200/10001`、成功重放 `200/0`。符合当前统一响应中间件的约定。

## 未验证与界限

- 没有在应用主机与 PostgreSQL 主机之间制造实际时钟偏移，因此时钟混用的调度影响仍是源码支持的条件性风险。
- 没有对跨机网络分区、数分钟以上的数据库故障或生产规模积压做容量测试。本轮数据库故障测试只覆盖专用容器暂停 5.5 秒再恢复。
- HTTP 200 且响应体读取失败的业务语义、列表时间字段契约、旧版空租约记录的安全回收宽限期需要产品与运维约定；本轮仅记录实际行为。
- Race 命令因回归断言失败而整体失败；其输出中没有 race 报告，但这不等同于全套 race 已通过。

## 建议的最小修复顺序

先处理 P1 的 Event 查询错误、旧租约回收、恢复批次隔离、取消状态和安全日志；每项保留对应失败测试，逐项转绿。随后修正状态矩阵与 Pool 停止并发行为。响应体 2xx、跨应用数据库约束、时间字段和时钟来源在明确契约后再做最小修改。每轮修复后重跑四项 Go 命令、两个 PostgreSQL 测试库的目标测试及一致性 SQL。本轮未修改正式业务逻辑，等待用户确认修复范围。
