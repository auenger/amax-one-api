# Feature: feat-same-channel-retry 同渠道退避重试（Claude Code 风格叠加）

## Basic Information
- **ID**: feat-same-channel-retry
- **Name**: 同渠道退避重试（Claude Code 风格叠加）
- **Priority**: 75
- **Size**: M
- **Dependencies**: 无（基于已完成的 feat-channel-failover）
- **Parent**: null
- **Children**: 无
- **Created**: 2026-06-22
- **Category**: backend

## Description
当对话/请求命中的渠道和模型出现可重试错误（超时、429 限流、瞬时网络抖动、5xx）时，参照 Claude Code 的重试行为：**先在同一个对话通道（命中的渠道，保持已建立的会话亲和与连接）上做多次指数退避重试**，重试间隔依次增加并叠加随机抖动（jitter）；当同渠道退避重试耗尽仍失败，再无缝衔接现有的 `RETRY_TIMES` 换渠道故障转移。最终形成「同渠道退避 N 次 → 换渠道 → 新渠道再退避」的两级叠加重试，最大化单次请求的成功率，减少因上游瞬时压力导致的对话中断。

核心区别于现状：当前 `controller/relay.go` 的重试是**立即换渠道**（每次 `CacheGetRandomSatisfiedChannel` 选不同渠道），而本 feature 在换渠道之前先在原渠道扛住瞬时抖动。

核心要求：
- 针对超时、429、瞬时网络错误等"上游临时压力"类错误，优先在原渠道做退避重试，而非立即换渠道
- 退避间隔指数增长 + jitter，避免雷同重试风暴
- 同渠道退避耗尽后，衔接现有换渠道 failover，不破坏既有重试/亲和/健康检查逻辑
- 退避参数（开关、次数、初始/最大延迟）通过系统选项配置，运维可调
- 总重试耗时受控，避免用户长时间空等

## User Value Points
1. **同渠道退避重试** — 请求在命中的渠道上遇到超时/429/瞬时错误时，自动在原渠道按指数退避多次重试（而非立即换渠道），对上游瞬时抖动具备"扛住"能力，提升对话连续性
2. **两级重试协同** — 同渠道退避与现有换渠道故障转移叠加，形成「原渠道退避 → 换渠道 failover → 新渠道退避」的 Claude Code 风格叠加重试，最大化成功率
3. **退避策略可配置** — 退避开关、重试次数、初始/最大延迟、jitter 等通过系统选项配置，运维可按上游特性调优

## Context Analysis

### Reference Code
- `aihub/controller/relay.go`（重试主循环 ~L178-227、`shouldRetry` ~L241-274、`relayHelper`）— **核心改造点**：当前在循环内每次 `CacheGetRandomSatisfiedChannel` 换渠道重试，需在换渠道前插入"同渠道退避重试"
- `aihub/middleware/distributor.go` — 渠道分发与选择
- `aihub/middleware/affinity.go` — 会话亲和（同 session 绑定同一渠道，是"同通道"概念的基础）
- `aihub/monitor/health.go`（`ShouldFailover` ~L616）— 重试时跳过不健康渠道的过滤
- `aihub/common/client/init.go`（~L45-54）— HTTP 客户端，`RelayTimeout` 控制请求级超时（当前默认 0 = 无超时）
- `aihub/common/config/config.go`（`RetryTimes` ~L101）— 现有换渠道重试次数
- `aihub/model/option.go` / `aihub/controller/option.go` — 系统选项注册与 API（配置项落点）
- `.env`（`RETRY_TIMES=3` L18、`CHANNEL_DISABLE_THRESHOLD=5` L19）

### Related Documents
- `CLAUDE.md` — 请求流、渠道路由、代理转发架构
- `project-context.md` — Critical Rules / Conventions

### Related Features
- `feat-channel-failover` — 渠道故障转移（现有换渠道重试机制，本 feature 的改造基础）
- `feat-channel-affinity` — 会话亲和路由（"同 session 同渠道"概念来源）
- `feat-rate-limit-exhaustion` — 429 Rate Limit 渠道自动禁用与恢复（429 处理，需协调避免与退避冲突）
- `feat-channel-smart-lb` — 智能负载均衡
- `feat-channel-skip-health-check` — 渠道跳过健康探针（重试时健康过滤）
- `feat-error-passthrough` — 上游错误透传
- `feat-affinity-fallback` / `feat-affinity-auto-bind` — Claude Code 会话亲和增强（自动绑定）

## Technical Solution
> 初步方案，实现时细化。

### 重试模型：两级叠加

```
请求 → 命中渠道 A → relayHelper 执行
                       ├─ 成功 → 返回
                       └─ 失败 ── shouldSameChannelRetry(err)?
                                    ├─ 否 → 走原有换渠道 failover
                                    └─ 是 → 同渠道 A 退避重试（backoff，最多 N 次）
                                              ├─ 某次成功 → 返回
                                              └─ N 次仍失败 → 换渠道 B（现有 RETRY_TIMES 循环）→ 新渠道 B 再走同渠道退避…
```

### 1. 退避工具（新建 `aihub/common/backoff/` 或 `aihub/relay/backoff.go`）
- 指数退避：`delay = min(base * 2^attempt, maxDelay) + jitter`
- jitter：随机 ±百分比，避免重试风暴（Go 运行时代码，正常使用 `math/rand`）

### 2. 错误分流（扩展 `shouldRetry`）
- **同渠道退避类**（上游临时压力，等一下可能恢复）：429、超时（context.DeadlineExceeded / net.Error.Timeout）、瞬时连接错误
- **直接换渠道类**（原渠道大概率持续不可用）：持续 5xx、渠道级禁用类错误（401/insufficient_quota 等仍走原有禁用逻辑）
- 400/2xx 不重试（沿用现状）

### 3. relay.go 重试循环改造
- 在现有 `for i := retryTimes; i > 0; i--` 换渠道循环**之内**，每次选定 channel 后、调用 `relayHelper` 失败时，若属于同渠道退避类错误，先在该 channel 上执行 backoff 重试子循环
- 同渠道退避期间 sleep 需可取消，响应 client 断连（`c.Request.Context().Done()`）

### 4. Streaming 边界（关键约束）
- 流式响应在**首个 SSE chunk 写入 response body 之前**可重试（此时未向客户端发送任何数据）
- 一旦首个 chunk 已 flush 给客户端，中途断流**不可重试**，只能返回错误
- 需在 adaptor 层暴露"是否已开始写 body"的状态，供重试判断

### 5. 配置项（`model/option.go` + `common/config/config.go`，沿用 OptionMap 模式）

| Key | 类型 | 默认值 | 说明 |
|-----|------|--------|------|
| `RetryBackoffEnabled` | bool | true | 是否启用同渠道退避重试 |
| `RetryBackoffTimes` | int | 3 | 同渠道退避重试次数 |
| `RetryBackoffBaseDelay` | int | 1 | 初始退避延迟（秒） |
| `RetryBackoffMaxDelay` | int | 30 | 单次最大退避延迟（秒） |
| `RetryBackoffJitter` | float | 0.3 | 抖动比例（0-1） |

### 6. 总耗时保护
- 同渠道退避 N 次 + 换渠道 RETRY_TIMES 次 的最坏总耗时需有上限，超过则停止重试返回最后错误，避免用户长时间空等

### 7. 实现说明 / 关键决策（2026-06-22 实现时细化）

**新增文件**
- `aihub/common/backoff/backoff.go` — `Delay(attempt, base, max, jitter)` 纯函数（零依赖，可单测）+ `MaxTotal` 预算估算
- `aihub/common/backoff/backoff_test.go` / `aihub/controller/same_channel_retry_test.go` — 单测

**改造文件**
- `aihub/controller/relay.go` — 新增 `shouldSameChannelRetry` + `relayWithSameChannelRetry`；`Relay()` 首次执行与换渠道循环改用 `relayWithSameChannelRetry`
- `aihub/common/config/config.go` — 6 个 `RetryBackoff*` 全局变量
- `aihub/model/option.go` — OptionMap 注册 + 解析

**关键决策**
1. **Streaming 边界用 `c.Writer.Written()`**：未改 38 个 adaptor，复用 gin 内建状态判断 response 是否已开始提交。项目 `controller/channel-test.go` 已用同款判断（`isStream && c.Writer.Written()`）。一旦 adaptor 调用 `WriteHeader`/写 body（流式首 chunk 或非流式错误响应），`Written()` 为 true，同渠道退避与换渠道均不再重试，避免破坏客户端已收到的部分响应。
2. **同渠道退避类错误**：429（限流窗口会恢复）、408/503/504（超时/临时不可用）→ 原渠道退避；500/502 等 5xx → 换渠道；400/2xx → 不重试（沿用 `shouldRetry`）。
3. **两级叠加**：`relayWithSameChannelRetry` 是「同渠道退避」层；耗尽后 `Relay()` 的 `RETRY_TIMES` 循环换渠道，新渠道再次进入 `relayWithSameChannelRetry`，形成 spec 重试模型图的完整链路。
4. **配置项 6 个**（spec 表 5 项 + `RetryBackoffTotalLimit`）：总耗时上限对应 Scenario 8，运维可调。
5. **退避可取消**：`select { case <-ctx.Done(): ...; case <-time.After(delay): }`，客户端断连立即终止，不浪费上游配额（Scenario 7）。
6. **不破坏既有逻辑**：换渠道循环的 `CacheGetRandomSatisfiedChannel` / `ShouldFailover` 健康过滤 / `lastFailedChannelId` 跳过 / 亲和映射记录全部保留；同渠道退避是其内的叠加子循环。

### 配置项（默认值与调优建议）

| Key | 默认 | 调优建议 |
|-----|------|---------|
| `RetryBackoffEnabled` | true | 上游不稳定时开启；调试可关以回退原「立即换渠道」行为 |
| `RetryBackoffTimes` | 3 | 同渠道退避次数；上游限流窗口长可增大，但会增加单请求延迟 |
| `RetryBackoffBaseDelay` | 1 (s) | 初始退避；上游恢复快可减小 |
| `RetryBackoffMaxDelay` | 30 (s) | 单次退避上限 |
| `RetryBackoffJitter` | 0.3 | 抖动比例 0-1，避免重试风暴 |
| `RetryBackoffTotalLimit` | 120 (s) | 单请求同渠道退避总预算，防止长时间空等 |

### 重试日志字段
`same-channel backoff: channel #{id} retry {attempt}/{times} after {delay} (last status={code}: {msg})`
成功：`... succeeded on attempt {n}/{times}`；终止：`client disconnected` / `budget {x} exhausted` / `error changed to status={code}` / `response started writing`。

## Acceptance Criteria (Gherkin)

### User Story
作为 ModelHub 的使用者（尤其 Claude Code 等 IDE 长会话场景），当上游渠道出现超时或限流时，我希望系统先在当前对话通道上自动退避重试，而不是立刻换渠道或直接报错，从而让对话更不容易中断。

### Scenarios (Given/When/Then)

**Scenario 1: 429 限流触发同渠道退避重试成功**
- Given 一个会话命中渠道 A 且 `RetryBackoffEnabled=true`
- When 渠道 A 返回 429 Too Many Requests
- Then 系统在渠道 A 上等待退避延迟后重试（不切换渠道）
- And 若某次重试成功，用户无感知地收到正常响应

**Scenario 2: 超时触发同渠道指数退避**
- Given 请求设置了请求级超时
- When 渠道 A 响应超时（context.DeadlineExceeded）
- Then 系统在渠道 A 上按指数退避重试，间隔依次增加（如 1s → 2s → 4s，叠加 jitter）

**Scenario 3: 同渠道退避耗尽后换渠道 failover**
- Given 渠道 A 连续 `RetryBackoffTimes` 次退避重试均失败
- Then 系统切换到下一个健康渠道 B（沿用现有 RETRY_TIMES + 健康过滤）
- And 在渠道 B 上继续同渠道退避流程

**Scenario 4: 客户端参数错误不触发任何重试**
- When 渠道 A 返回 400 Bad Request
- Then 不做同渠道退避、也不换渠道，直接返回错误给客户端

**Scenario 5: Streaming 首个 token 前可重试，之后不可**
- Given 一个流式请求
- When 在首个 SSE chunk 发出前渠道 A 失败
- Then 可以同渠道退避重试
- But 当首个 chunk 已发给客户端后失败，则不重试，直接返回错误

**Scenario 6: 开关关闭时回退原行为**
- Given `RetryBackoffEnabled=false`
- When 渠道 A 返回 429
- Then 沿用原有"立即换渠道"行为，不做同渠道退避

**Scenario 7: 客户端断连终止重试**
- Given 同渠道退避等待中
- When 客户端主动断开连接
- Then 立即停止后续重试，不浪费上游配额

**Scenario 8: 总耗时上限保护**
- Given 同渠道退避与换渠道重试叠加
- When 累计重试耗时达到上限
- Then 停止重试，返回最后一次错误

### General Checklist
- [x] 不破坏现有换渠道 failover、会话亲和、健康检查逻辑
- [x] 退避等待期间响应客户端断连（避免无效重试）
- [x] streaming 首 chunk 前后重试边界正确
- [x] 429 与 `feat-rate-limit-exhaustion` 的自动禁用逻辑协调（退避优先，禁用兜底）
- [x] 退避参数可通过系统选项动态配置，无需重启
- [x] 重试过程有日志（attempt、延迟、渠道、错误），便于排查

## Merge Record
- **Completed**: 2026-06-22
- **Branch**: feature/same-channel-retry
- **Merge Commit**: 5320d7b (Merge feature/same-channel-retry)
- **Feat Commit**: a7db9c0（实现）, f0860db（start）
- **Archive Tag**: feat-same-channel-retry-20260622
- **Merged To**: main
- **Conflicts**: none（rebase no-op，clean ort merge）
- **Verification**: PASSED — 单测 6/6，Gherkin 8/8（代码分析），gofmt/vet/build 全过（详见 `evidence/verification-report.md`）
- **Stats**: 2 commits，11 files changed（+557/-35 代码；含 spec/task/checklist/evidence 文档）
- **Duration**: same-day（2026-06-22）
