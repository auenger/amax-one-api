# Tasks: feat-same-channel-retry

## Task Breakdown

### 1. 退避工具与错误分流
- [x] 新建退避工具（指数退避 + jitter）：`aihub/common/backoff/backoff.go`（`Delay` + `MaxTotal`，纯函数零依赖）
- [x] 扩展错误分流：`shouldSameChannelRetry`（429/408/503/504 → 同渠道退避；500/502 等 → 换渠道；400/2xx → 不重试）

### 2. relay.go 重试循环改造
- [x] 新增 `relayWithSameChannelRetry`：在选定渠道上执行 relayHelper，失败时若属同渠道退避类则原渠道指数退避重试
- [x] `Relay()` 首次执行与换渠道循环均改用 `relayWithSameChannelRetry`（形成「同渠道退避 N → 换渠道 → 新渠道再退避」两级叠加）
- [x] 退避等待响应 `c.Request.Context().Done()`（客户端断连立即终止）
- [x] 同渠道退避耗尽后衔接现有换渠道 failover（保留 RETRY_TIMES + 健康过滤 + 亲和）
- [x] 总耗时上限保护（`RetryBackoffTotalLimit` 预算 + 每次延迟 clamp 到剩余预算）

### 3. Streaming 边界处理
- [x] 用 `c.Writer.Written()` 判断 response 是否已开始提交（首 chunk/header 已发即不可重试）
  - **决策**：未改 38 个 adaptor，复用 gin 内建状态（项目 `channel-test.go` 已用同款判断），覆盖「首 chunk 前可重试、之后不可」
- [x] 在 `relayWithSameChannelRetry` 与换渠道循环两处均加 `Written()` 守卫

### 4. 配置项
- [x] `common/config/config.go` 添加 6 个全局变量（Enabled/Times/BaseDelay/MaxDelay/Jitter/TotalLimit）
- [x] `model/option.go` 注册 `InitOptionMap` + `updateOptionMap` 解析（沿用 OptionMap 模式，运维可动态配置）
- [x] `controller/option.go` API 复用通用 option 读写端点（无需新增，6 项自动可读写）
- [x] 默认值：enabled=true, times=3, base=1s, max=30s, jitter=0.3, totalLimit=120s

### 5. 日志与可观测
- [x] 重试过程日志：attempt 编号、退避延迟、渠道 ID、上次错误状态码与消息、成功/终止原因（断连/预算耗尽/错误类型变化/body 已写）

### 6. 测试与验证
- [x] 单元测试：退避算法（`backoff_test.go` 5 例：指数、封顶、jitter 范围、坏输入默认值、MaxTotal）
- [x] 单元测试：错误分流（`same_channel_retry_test.go`：429/408/503/504→true，500/502/400/401/403/200/0→false）
- [x] 编译验证：`go build ./common/... ./controller/... ./model/... ./relay/...` 通过；`go vet` 通过；gofmt 通过
- [ ] 集成验证（429/超时/streaming 边界实跑）：需运行环境，verify 阶段处理
- [ ] 回归（现有 failover/亲和/健康检查不受影响）：复用现有 RETRY_TIMES 循环结构，逻辑未改，verify 阶段回归

## Files Changed
- `aihub/common/backoff/backoff.go` (new) — 指数退避 + jitter 工具
- `aihub/common/backoff/backoff_test.go` (new) — 退避算法单测
- `aihub/controller/relay.go` (modified) — `shouldSameChannelRetry` + `relayWithSameChannelRetry` + `Relay` 改造 + streaming 守卫
- `aihub/controller/same_channel_retry_test.go` (new) — 错误分流单测
- `aihub/common/config/config.go` (modified) — 6 个退避配置变量
- `aihub/model/option.go` (modified) — OptionMap 注册 + 解析

## Progress Log
| Date | Progress | Notes |
|------|----------|-------|
| 2026-06-22 | 创建 feature，进入 pending | 初步技术方案已定 |
| 2026-06-22 | start-feature | 分支 feature/same-channel-retry，worktree ../aihub-same-channel-retry |
| 2026-06-22 | 实现完成 | 6 任务全部实现，单测通过，编译/vet/gofmt 通过 |
