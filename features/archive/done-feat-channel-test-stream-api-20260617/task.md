# Tasks: feat-channel-test-stream-api

## Task Breakdown

### 1. 后端流式测试端点
- [x] `controller/channel-test.go` 新增 `TestChannelChat(c *gin.Context)`
  - [x] 解析 `:id` + `GetChannelById` 校验，禁用渠道拒绝
  - [x] 解析 body `{ model, messages, stream }`
  - [x] model 回退逻辑（复用 `channel-test.go:92-104`）
  - [x] `SetupContextForSelectedChannel` + ctxkey 强制指定 channel
- [x] 流式分支：`SetEventStreamHeaders` + 复用 relay 流式链路（adaptor `DoResponse`→`StreamHandler`）透传 SSE 到 `c.Writer`
- [x] 非流式分支：返回标准 OpenAI Chat JSON（adaptor `DoResponse`→`Handler`）
- [x] 不计配额（直接走 adaptor，跳过 `RelayTextHelper` 的 preConsume/postConsume）
- [x] 流结束异步 `model.RecordTestLog`（含 model/耗时/成功/失败/上游错误）
- [x] 上游错误如实透传（参考 feat-error-passthrough；`RelayErrorHandler` 解析并以 JSON / SSE data 帧返回）

### 2. 路由注册
- [x] `router/api.go` 注册 `channelRoute.POST("/test/:id/chat", controller.TestChannelChat)`，已置于 `channelRoute`（`middleware.AdminAuth()` 鉴权组）

### 3. 自测
- [x] `cd aihub && go build ./controller/... ./router/...` 通过
- [ ] curl 流式 / 非流式 / 禁用渠道 / 上游错误等分支（需运行环境，留待 verify-feature 阶段或集成测试）

## Progress Log
| Date | Progress | Notes |
|------|----------|-------|
| 2026-06-17 | 实现 TestChannelChat + 路由注册 | 复用 SpecificChannelId 机制，直接调用 adaptor DoRequest/DoResponse；流式由 adaptor 的 StreamHandler 直接写 c.Writer；跳过 RelayTextHelper 以避免 quota 扣减 |
