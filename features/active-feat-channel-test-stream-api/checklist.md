# Checklist: feat-channel-test-stream-api

## Development
- [x] `TestChannelChat` 实现完成
- [x] 路由注册在 session 管理员鉴权组内（`channelRoute` 已挂 `middleware.AdminAuth()`）
- [x] 复用 relay 流式链路 + SpecificChannelId（adaptor DoRequest/DoResponse + ctxkey），未重写 adaptor

## Code Quality
- [x] gofmt 标准格式
- [x] 直接写 `c.Writer` 实现真实 SSE（非 httptest.NewRecorder）
- [x] 不计配额、仅记测试日志（绕开 RelayTextHelper 的 preConsume/postConsume）

## Testing
- [ ] curl 流式/非流式/禁用渠道/上游错误 分支均符合预期（需运行环境）
- [x] `go build ./controller/... ./router/...` 通过

## Documentation
- [x] spec.md 技术方案与实现一致
