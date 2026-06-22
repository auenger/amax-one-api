# Checklist: feat-same-channel-retry

## Completion Checklist

### Development
- [x] 所有 task 完成
- [x] 代码自测通过（单测 + 编译 + vet + gofmt）
- [x] 不破坏现有换渠道 failover / 会话亲和 / 健康检查（复用 RETRY_TIMES 循环，仅在其内叠加同渠道退避子循环）

### Code Quality
- [x] Go 代码符合 gofmt 标准（gofmt -l 无输出）
- [x] 配置项沿用 OptionMap 模式，命名与现有 Fallback/Retry 一致（RetryBackoff* 前缀）
- [x] 退避等待可被客户端断连取消（select ctx.Done()）

### Testing
- [x] 退避算法单元测试（backoff_test.go，5 例全过）
- [x] 错误分流单元测试（same_channel_retry_test.go，11 case 全过）
- [ ] 429 / 超时 / streaming 边界场景验证（集成，verify 阶段）
- [ ] 现有重试与路由回归测试通过（verify 阶段）

### Documentation
- [x] spec.md Technical Solution 填写实现细节（见「实现说明 / 关键决策」小节）
- [x] 配置项说明（默认值、调优建议）—— 见 spec.md 配置项表
- [x] 重试日志字段说明 —— 见 spec.md「重试日志」小节

## Verification Record
- **Date**: 2026-06-22
- **Status**: PASSED（代码分析 + 单元测试层面）
- **Mode**: --auto-fix
- **Results**:
  - 实现任务 14/14 完成
  - 单元测试 6/6 PASS（backoff 5 + shouldSameChannelRetry 1）
  - Gherkin 8/8 PASS（代码分析，逐场景见 evidence/verification-report.md）
  - gofmt / go vet / go build 全过
  - 不破坏现有 failover / 亲和 / 健康检查
- **未覆盖**: 集成实跑（真实 429/超时/streaming）与全链路回归需 DB+Redis+上游运行环境
- **Evidence**: `evidence/verification-report.md`、`evidence/test-results.txt`
- **Issues**: 无阻断
