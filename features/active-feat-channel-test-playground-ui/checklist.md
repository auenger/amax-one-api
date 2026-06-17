# Checklist: feat-channel-test-playground-ui

## Development
- [x] `ChannelTestPlayground` 组件完成
- [x] 菜单"测试"项 + 行内测速按钮两个入口都打开同一弹窗
- [x] 模型列表来自渠道 `models` 字段
- [x] SSE 逐字流式渲染（fetch + getReader）
- [x] 关闭弹窗 AbortController 中止请求

## Code Quality
- [x] MUI 5 组件 + 函数组件 + hooks，JSX
- [x] 错误如实展示，loading 态明确
- [x] 不破坏现有全量测试按钮与响应时间标签行为（ResponseTimeLabel 既有 onClick 保留）

## Testing
- [ ] 入口可发现、选模型、流式渲染、错误展示、关闭中止 真机联调（需运行环境）
- [x] `npm run build` 通过

## Documentation
- [x] spec.md 技术方案与实现一致

## Verification Record
- 2026-06-17 · verify-feature · PASS · 5/5 Gherkin 场景代码分析通过，npm run build 绿；运行时 E2E 留待集成环境。证据见 evidence/verification-report.md
