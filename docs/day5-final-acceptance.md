# EventRelay Day 5 最终验收报告

基准 HEAD：`05ad0ff`。本轮未 commit、push、merge，未连接生产数据库，未改 ROADMAP.md 或上一轮审查报告。保留 Gin、GORM、PostgreSQL、Worker Pool、Lease、ClaimToken 和数据库调度架构，无新增第三方依赖。

## 14 项问题

以下编号按上一轮审查报告表格顺序排列；每项均已实施，证据为本轮真实执行的测试。

| # | 状态与问题 | 涉及文件、关键修改 | 测试证据 |
|---|---|---|---|
| 1 | 已修复：临时 Event 查询错误导致永久失败 | worker/delivery.go、outcome.go、webhook/errors.go：临时查询、永久缺失、序列化、HTTP 传输使用不同类别；取消先于查询异常分类 | TestTransientEventLookupFailure、TestTransientEventLookupRespectsMaxAttempts、TestEventLookupCancellationBeforeSend、TestClassifyResult |
| 2 | 已修复：旧版空 lease 任务停滞 | migrations/repair_legacy_processing.sql：停机及截止时间前提；识别两种计数时代，UNKNOWN 与额度占用，审计前后快照；在线恢复不增加旧版兼容分支 | RepositoryIntegration/legacy_missing_lease_remains_stuck（改为验证迁移）、TestLegacyFinishTimeCountMigration：首轮、最后额度、拒绝未停机、幂等、审计 |
| 3 | 已修复：异常 Attempt 阻塞健康恢复 | repository/delivery.go、ddl.sql、day5_reliability.sql：逐条独立事务、250ms 单条期限，候选及领取双重 SKIP LOCKED；异常保留、记录诊断并公平轮转 | bad_attempt_does_not_block_healthy_recovery、TestRecoveryBatchFairnessAndSQLIsolation、TestRecoveryAttemptLockDoesNotRollbackHealthyTask、TestRecoverySkipsLockedDeliveryBeforeBatchLimit |
| 4 | 已修复：投递及数据库日志泄露敏感 URL | worker、database、middleware、router、cmd、webhook/errors.go：安全类别/类型、GORM Silent、panic 与访问日志收口、历史错误 API 白名单 | TestSensitiveEndpointErrorsAreNotLogged、TestCanceledBeforeSendAndHistoricalErrorRedaction；日志调用点审查 |
| 5 | 已修复：发送后取消被记为确定失败 | webhook/client.go 使用 httptrace 标记请求头发送开始；worker/delivery.go 保存 UNKNOWN；outcome.go 按剩余额度决定任务状态 | 端到端主动停机取消、TestCancellationAfterSendingIsRetryableWithinLimit、TestEventLookupCancellationBeforeSend、TestCanceledBeforeSendAndHistoricalErrorRedaction |
| 6 | 已修复：状态转换矩阵错误 | model/delivery.go：PENDING/RETRYING 可领取，FAILED 不可原地重新领取 | TestDeliveryStatusTransitions 全部 25 组合保留并通过 |
| 7 | 已修复：Submit/Stop 竞争与关闭通道 panic | worker/pool.go：stopped、停止通知与提交登记受同一锁保护；等待在途 Submit 结束再关闭 jobs；inFlight 锁不跨 channel send | TestSubmitAfterStopReturnsError、TestPoolCapacityDuplicateAndStop、TestConcurrentSubmitStop；全套 race |
| 8 | 已修复：数据库操作无界等待 | repository/*.go、config/worker.go、worker/delivery.go、recovery.go：3s Repository 上限；可配置 Worker 更短期限；实际租约缓冲覆盖 Claim/Event/Finish 预算 | TestRepositoryDeadlineAndDatabaseClock、Attempt 行锁与 Delivery 行锁恢复、TestPostgresTemporaryOutageAndRecovery |
| 9 | 已修复：2xx body 错误与成功状态矛盾 | webhook/client.go、errors.go、worker/delivery.go、outcome.go：最终状态码决定结果；body 错误独立类别，成功 Attempt 可保留安全诊断 | TestResponseBodyLimitAndReadError、TestResponseBodyErrorCategoryOverridesCancellation、TestResponseBodyTimeoutKeepsSuccess、端到端 large 单次成功 |
| 10 | 已修复：Replay 缺少数据库应用隔离 | ddl.sql、day5_reliability.sql：UNIQUE(application_id,id) + FOREIGN KEY(application_id,replay_of_id)，保留原 Replay Key 唯一约束 | database_cross-application_replay_behavior 改为必须拒绝；并发同/异 Key Replay、跨应用 API 查询与重放 |
| 11 | 已修复：调度时钟混用 | repository/delivery.go：扫描、Claim、首次/Replay 调度、Finish 重试及恢复统一 PostgreSQL 时钟；Worker 仅算相对 RetryDelay；HTTP 仍用 time.Since | TestRepositoryDeadlineAndDatabaseClock 验证数据库相对重试时间及到期资格；完整端到端重试 |
| 12 | 已修复：ShouldRetry 与实际分类不一致 | worker/retry.go 删除未使用入口；retry_test.go 对应测试改为验证唯一分类入口，保持本地错误不可重试及额度边界断言 | TestLocalErrorsArePermanent、TestClassifyResult、TestDecideOutcomeAttemptBoundary |
| 13 | 已修复：示例 Receiver 非法 JSON 返回 nil | examples/receiver/main.go：非法 JSON/null 返回明确错误，读取失败保留原始 MaxBytesError | TestInvalidJSONIsRejected、TestOversizePreservesMaxBytesError（含 HTTP 413） |
| 14 | 已修复：列表缺少首次/最近尝试时间 | repository/delivery.go 单条 LATERAL 聚合 SQL，model/delivery.go 只读映射，handler/delivery.go、dto/delivery.go、Swagger 同步契约 | 端到端列表与详情时间非空且精确相等；Swagger 12 个既有 path 保留，OpenAPI 3.1 与字段描述检查 |

表中文件短路径除 migrations、examples 外均相对 internal/。另外，`webhook/errrors.go` 已更名为 `errors.go`；一致性 SQL 扩充并内置 ON_ERROR_STOP，正向成功、注入违规后非零退出均已验证。Claim、Finish、单任务 RecoverExpired 的原子性及 ClaimToken 保护保留。

## 最终命令与真实结果

数据库环境变量全部显式设置：EVENTRELAY_TEST_DSN 指向 eventrelay_day5_repo_final，EVENTRELAY_E2E_DSN 指向 eventrelay_day5_e2e_acceptance，EVENTRELAY_FAULT_CONTAINER=eventrelay-day5-final。两个数据库位于本次独立 postgres:17 容器，127.0.0.1:55435。GOCACHE=/tmp/eventrelay-go-cache。

计数按 go test -json 的 Test pass/fail/skip 事件统计，包含父测试及子测试，不重复计入 package 汇总。所有数据库测试均执行，没有因缺少环境变量跳过；WorkerChildProcess 是子进程测试入口，由真实杀进程测试调用。

| 批次/命令 | 退出码 | 通过 | 失败 | 跳过 |
|---|---:|---:|---:|---:|
| batch1 | 0 | 71 | 0 | 0 |
| batch2 | 0 | 19 | 0 | 0 |
| batch3 | 0 | 22 | 0 | 0 |
| batch4 | 0 | 19 | 0 | 0 |
| build | 0 | — | — | — |
| vet | 0 | — | — | — |
| test | 0 | 100 | 0 | 0 |
| race | 0 | 100 | 0 | 0 |

各批次的完整命令如下（在上述隔离环境执行）：

```bash
go test ./internal/model ./internal/webhook ./internal/worker -run TestDeliveryStatus|TestHTTP|TestResponse|TestTimeout|TestRetry|TestClassify|TestLocal|TestDecide|TestCancel|TestEvent|TestTransient|TestDeliveryWorkerEndToEnd -json -count=1
go test ./internal/repository ./internal/worker -run TestRepositoryIntegration/(concurrent|claim|finish|expired|exhausted|bad)|TestPool|TestSubmit|TestConcurrentSubmit|TestRecovery|TestRepositoryDeadline|TestWorkerProcessKillAndRestart|TestPostgresTemporary -json -count=1
go test ./internal/repository ./internal/worker -run TestRepositoryIntegration|TestLegacy|TestDeliveryWorkerEndToEnd -json -count=1
go test ./examples/receiver ./internal/webhook ./internal/worker -run TestInvalidJSON|TestOversize|TestHTTP|TestResponse|TestTimeout|TestCanceledBefore|TestSensitive -json -count=1
go build ./...
go vet ./...
go test ./... -json -count=1
go test ./... -race -json -count=1
```

-json 只用于记录测试计数；最终 build/vet/test/race 均覆盖 ./...，count=1 禁用缓存。机器可读证据见 day5-verification.json，原始输出留于 /tmp/day5-evidence/，每个批次各有 .log 和 .json。Swagger 生成命令：

```bash
GOCACHE=/tmp/eventrelay-go-cache /tmp/eventrelay-swag2 init   -d cmd/server,internal/dto,internal/handler,internal/router -g main.go   --parseInternal --v3.1 --output docs --outputTypes json,yaml
```

使用本机已缓存的 swag v2.0.0-rc6 源码构建临时生成器，没有添加项目依赖。生成退出码 0；响应契约检查退出码 0，保留全部 12 个既有 path。

Repository 的并发领取/回滚、过期租约、旧 token、并发恢复、异常隔离、行锁隔离和公平性均执行。Worker 测试实际终止子进程后重启；PostgreSQL 故障测试实际暂停本次专用容器 5.5 秒后恢复；HTTP/API 覆盖 200/400/429/503、重试后成功、超时、超限响应体、中断连接、并发重放与跨应用隔离，同时检查 HTTP 状态与 JSON code。

## 一致性与迁移证据

两个最终测试库的一致性脚本均返回 0 条违规、退出码 0；在事务内故意插入额外 Attempt 产生计数不一致，脚本退出码 3（预期非零），连接结束时事务回滚。该负向验证不是失败验收项。

增量 Schema SQL 已在先前两个专用测试库成功应用，退出码均为 0；最终两个全新库通过初始化 DDL 建表后运行所有测试。旧版修复脚本由集成测试在独立连接上实际执行，覆盖两种计数时代与审计。迁移步骤、停机前提、截止时间、歧义数据处理及配置说明见 day5-migration.md。没有自动迁移用户业务数据库。

## 中间失败与修正

初始基线仍复现上一轮缺陷；沙箱内 HTTP 监听受限的命令也退出 1，后续获准在沙箱外使用本机隔离环境验证。首次 E2E 因数据库名不满足安全前缀退出 1，未降低安全校验。早期 Swagger 调用因生成器版本或扫描目录不正确退出 1，最终改用原 OpenAPI 3.1 所需的缓存 v2 生成器并补齐 router 目录。

独立审阅发现保存点不能隔离共享 Context 超时，已改独立逐行事务；复审发现候选扫描行锁饥饿，新增测试先退出 1，再以双重 SKIP LOCKED 修复。一次中间 race 退出 1（96 通过、3 失败事件），实际观察到 HTTP 成功但 25ms Finish 超时导致再次投递，并且新行锁回归测试当时尚未修复；最终扩大单操作预算并相应覆盖租约缓冲，保留原有成功任务只尝试一次的断言。未删、跳过或降低原测试要求。

一次对早期故障注入库的一致性检查退出 3，发现 5 条旧测试诊断残留；已修正测试夹具恢复诊断字段的逻辑，最终在全新库执行后 0 违规，没有通过删除异常业务记录使检查成功。以上中间失败不被替换成“从未失败”。

## 风险及未验证范围

- UNKNOWN 表示真实发送结果不确定，允许额度内重试；系统仍为至少一次投递，不能承诺 exactly once。DB 写回或网络故障期间接收端仍应按 EventID 幂等处理。
- 尚未做跨机真实时钟偏移、长时间网络分区、分钟级数据库停机或生产规模积压/执行计划测试；不能据此声称大规模性能提升。调度时钟统一有源码与数据库相对时间测试支持。
- 单任务恢复 250ms 与 Repository 3s 是有限预算；长时间行锁或高延迟环境可能写诊断并在后续扫描重试，需监控 recovery_error。异常记录不会静默丢弃。
- 生产历史错误原文和已有外部日志没有批量删除；API 已隐藏非白名单原文。审计表包含 endpoint 快照，应限制数据访问。
- 增量约束验证需要维护窗口，遇到既有违规会报错回滚；旧版迁移的停机和截止时间由运维核验。脚本未在任何业务库执行。
- 安全日志刻意隐藏原始 SQL/URL/错误文本，排障须结合安全错误类型、任务 ID、数据库指标及受控数据检查。

独立复审最新结论：未发现剩余 Critical/Important 代码问题。该结论仅针对当前变更与已执行的隔离环境验证，不代替生产迁移和容量验收。

## Git diff 摘要

```text
 cmd/server/main.go                      |   4 +-
 cmd/worker/main.go                      |   5 +-
 docs/swagger.json                       |   4 +-
 docs/swagger.yaml                       |   4 +-
 examples/receiver/main.go               |   4 +-
 internal/config/worker.go               |   2 +
 internal/database/database.go           |  12 +-
 internal/dto/delivery.go                |  10 +-
 internal/handler/delivery.go            |   7 +-
 internal/middleware/error.go            |   3 +-
 internal/middleware/recovery.go         |   5 +-
 internal/model/delivery.go              |   5 +-
 internal/repository/application.go      |  14 +++
 internal/repository/delivery.go         | 215 ++++++++++++++------------------
 internal/repository/delivery_attempt.go |   2 +
 internal/repository/event.go            |  10 ++
 internal/repository/subscription.go     |  14 +++
 internal/router/router.go               |   5 +-
 internal/webhook/client.go              |  22 +++-
 internal/webhook/errrors.go             |  41 ------
 internal/worker/delivery.go             |  77 ++++++++----
 internal/worker/outcome.go              |  16 ++-
 internal/worker/pool.go                 |  25 +++-
 internal/worker/recovery.go             |   9 +-
 internal/worker/retry.go                |  12 --
 migrations/ddl.sql                      |  10 +-
 26 files changed, 303 insertions(+), 234 deletions(-)
```

上述 git diff 仅计入已跟踪文件；未跟踪的第一轮测试仍保留。新增 timeout.go、webhook/errors.go、两份迁移 SQL 及本次验收文档/证据 JSON 也属于本次交付。ROADMAP.md 与 docs/day5-reliability-review.md 没有改写。未 stage、commit、push 或 merge。
