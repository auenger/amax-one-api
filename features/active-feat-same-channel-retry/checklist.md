# Checklist: feat-same-channel-retry

## Completion Checklist

### Development
- [ ] 所有 task 完成
- [ ] 代码自测通过
- [ ] 不破坏现有换渠道 failover / 会话亲和 / 健康检查

### Code Quality
- [ ] Go 代码符合 gofmt 标准
- [ ] 配置项沿用 OptionMap 模式，命名与现有 Fallback/Retry 一致
- [ ] 退避等待可被客户端断连取消

### Testing
- [ ] 退避算法单元测试
- [ ] 错误分流单元测试
- [ ] 429 / 超时 / streaming 边界场景验证
- [ ] 现有重试与路由回归测试通过

### Documentation
- [ ] spec.md Technical Solution 填写实现细节
- [ ] 配置项说明（默认值、调优建议）
- [ ] 重试日志字段说明
