# Day 5 数据库迁移与运行契约

本次未对业务数据库执行任何 SQL。初始化使用 `migrations/ddl.sql`；已有数据库使用以下增量步骤。不得在旧版 Worker 仍运行时修复遗留 PROCESSING。

## 执行顺序

1. 在维护窗口停止所有旧版 Worker，确认没有旧进程能够继续发送 HTTP 或写回结果。备份数据库，并由运维选定过去的截止时间；设置值是操作人员对停机事实的确认，脚本不能代替进程核验。
2. 只读检查空租约任务数量与 ID，不输出 endpoint 或原始错误：

```sql
SELECT id, attempt_count, max_attempts, updated_at
FROM deliveries WHERE status='PROCESSING' AND lease_until IS NULL ORDER BY id;
```

3. 若存在旧任务，在同一 psql 会话设置停机声明与截止时间，并显式开启失败退出。将下面的时间替换为已审核的截止时间：

```bash
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 \
  -c "SET eventrelay.legacy_workers_stopped='on'; SET eventrelay.legacy_cutoff='2026-12-01T00:00:00Z'" \
  -f migrations/repair_legacy_processing.sql
```

脚本锁定 deliveries 与 delivery_attempts，逐条校验计数及连续序列。新版有当前 PROCESSING Attempt 时，仅将该次改为 UNKNOWN；旧版在完成时计数，脚本为未落盘的在途尝试增加一次额度占用，并建立 UNKNOWN 记录。旧版开始时间使用原 updated_at 估计，错误文本和审计均明确这一点。原有成功、失败历史不被改写。剩余额度进入 RETRYING，最后一次额度进入 FAILED。缺少停机声明、截止时间不安全、历史序列不完整、无法识别的领取形态或旧版计数已耗尽时，整次修复报错回滚，须人工核验；禁止简单重置为 PENDING。

`legacy_processing_repair_audit` 保留原行、修复后行、处理语义、执行账户与时间。无待修复记录时重跑不会新增审计。审计含 endpoint 快照，应按业务数据控制读取权限。

4. 应用增量 Schema，并验证全部约束：

```bash
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 -f migrations/day5_reliability.sql
psql "$MIGRATION_DSN" -v ON_ERROR_STOP=1 -f scripts/check_consistency.sql
```

增量脚本增加恢复诊断字段、UNIQUE(application_id,id)、Replay 复合外键和 PROCESSING 领取信息约束。旧的 replay key 唯一约束保留。发现现有跨应用 Replay 或不一致领取信息时迁移失败，不能静默删除记录。该 Schema 脚本是一次性迁移，成功后不应重复执行。DDL 的 lock_timeout 为 3 秒、statement_timeout 为 30 秒；失败后整个事务回滚。

5. 确认检查成功后部署新 Worker。回滚代码时保留新 Schema，不启动采用旧计数协议的 Worker；如确需降级，由运维另行制定维护窗口和数据协议转换。

## 超时、恢复与状态契约

Repository 每次操作最多 3 秒，调用方更早的 deadline 优先。`WORKER_DATABASE_TIMEOUT` 默认 3 秒，可为 Worker 设置更短期限；Repository 的 3 秒上限仍有效。Worker 的单次 Claim、Event 查询、Finish 期限还受配置 LeaseBuffer 限制；Claim 实际租约缓冲至少覆盖三次数据库操作的预算，因此小 LeaseBuffer 不会被机械拆为几个过短的期限。默认 LeaseBuffer 为 15 秒。租约不替代 ClaimToken 条件更新。

恢复候选扫描与逐行领取都使用 SKIP LOCKED。每条任务独立事务，单条恢复及诊断更新分别最多 250ms，整次调用最多 3 秒或调用方更早的 deadline。异常记录保持原状态，写入 recovery_error 与 recovery_checked_at，并轮转到尚未检查记录之后；不删除任务、不伪造 Attempt。运维应处理 recovery_error；一致性脚本发现该字段会明确失败。恢复成功会清除诊断字段。扫描中即使后续任务失败，已提交健康任务也不回滚。

调度资格、初次调度、Replay、重试绝对时间、恢复调度均来自 PostgreSQL。Worker 只产生 RetryDelay，Repository 用 clock_timestamp() 生成 next_attempt_at。HTTP Duration 使用 Go 单调时间差。

收到最终 HTTP 状态码后，以状态码确定结果：2xx 成功，429/5xx 在额度内重试，其余最终状态失败。响应体读取失败或超限独立分类，可在成功 Attempt 上留下安全诊断，不触发重新投递。发送前主动取消记 FAILED；请求头开始发送、未收到最终状态码时主动取消记 UNKNOWN，根据剩余额度进入 RETRYING 或 FAILED。临时 Event 查询错误可重试，永久缺失及序列化错误不可重试。

列表与详情的 first_attempt_at/last_attempt_at 都表示 Attempt.started_at 的最小值/最大值，包含 PROCESSING/UNKNOWN，无记录时为 null。列表通过一条 SQL 聚合查询取得，不逐项查询数据库。

## 敏感信息与检查范围

生产 GORM 禁止输出原始 SQL 与错误；HTTP、数据库错误只记录安全类别或类型，Gin 不输出原始 URL query 和 panic 内容。API 对历史原始 error_message 使用白名单显示。历史数据库原文与已经产生的外部日志没有被删除或批量重写，仍须按原有访问权限和保留政策管理。

一致性检查内置 ON_ERROR_STOP，发现违规 RAISE EXCEPTION，退出非零；覆盖领取信息、计数/序列、当前 Attempt、额度、Replay 隔离/唯一约束、恢复诊断、长时间过期租约等。应在测试完成或维护窗口运行；并发故障注入测试会暂时制造违规，不能在注入中途当作最终验收结果。
