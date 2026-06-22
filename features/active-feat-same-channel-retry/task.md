# Tasks: feat-same-channel-retry

## Task Breakdown

### 1. 退避工具与错误分流
- [ ] 新建退避工具（指数退避 + jitter）：`aihub/common/backoff/` 或 `aihub/relay/backoff.go`
- [ ] 扩展错误分流：区分"同渠道退避类"（429/超时/瞬时网络）与"直接换渠道类"错误

### 2. relay.go 重试循环改造
- [ ] 在换渠道循环内插入"同渠道退避重试"子循环
- [ ] 退避等待响应 `c.Request.Context().Done()`（客户端断连终止）
- [ ] 同渠道退避耗尽后衔接现有换渠道 failover
- [ ] 总重试耗时上限保护

### 3. Streaming 边界处理
- [ ] adaptor 层暴露"是否已开始写 response body"状态
- [ ] 首 chunk 前失败可重试、首 chunk 后失败不重试

### 4. 配置项
- [ ] `common/config/config.go` 添加 5 个全局变量
- [ ] `model/option.go` 注册选项 + `updateOptionMap` 解析
- [ ] `controller/option.go` 确认 API 可读写
- [ ] `.env` / 默认值设定

### 5. 日志与可观测
- [ ] 重试过程日志（attempt、延迟、渠道 ID、错误类型）
- [ ] （可选）日志/报表体现"经退避重试成功"

### 6. 测试与验证
- [ ] 单元测试：退避算法、错误分流
- [ ] 集成验证：429/超时场景同渠道退避、耗尽换渠道、streaming 边界
- [ ] 回归：现有 failover/亲和/健康检查不受影响

## Progress Log
| Date | Progress | Notes |
|------|----------|-------|
| 2026-06-22 | 创建 feature，进入 pending | 初步技术方案已定 |
