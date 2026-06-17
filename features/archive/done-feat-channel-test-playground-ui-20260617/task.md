# Tasks: feat-channel-test-playground-ui

## Task Breakdown

### 1. Playground 弹窗组件
- [x] 新增 `views/Channel/component/ChannelTestPlayground.js`
  - [x] Dialog 弹窗，标题含渠道名 + ID
  - [x] 模型下拉（解析 `item.models`，默认第一个）
  - [x] prompt 多行输入 + 发送按钮
  - [x] 响应区流式渲染（`fetch` + `response.body.getReader()` 解析 `data:`）
  - [x] 状态条：loading / 耗时 / 错误（error 色高亮）
  - [x] 关闭弹窗 `AbortController.abort()` 中止请求

### 2. 入口接入
- [x] `TableRow.js` 操作菜单（Popover）新增"测试" MenuItem
- [x] `TableRow.js` 响应时间列旁增加测速图标 IconButton（IconBolt）
- [x] 两个入口打开同一弹窗（TableRow 内部持有 open 状态）

### 3. 联调与自测
- [x] 调用 `POST /api/channel/test/:id/chat`，`{ model, messages, stream: true }`
- [ ] 流式逐字渲染、耗时/错误展示验证（需运行环境，留待 verify/集成）
- [ ] `cd aihub/web/web && npm run build` 通过（verify-feature 阶段执行）
- [ ] rebuild.sh 嵌入前端（complete/部署阶段执行）

## Progress Log
| Date | Progress | Notes |
|------|----------|-------|
| 2026-06-17 | 新增 ChannelTestPlayground + TableRow 接入 | fetch+getReader 解析 SSE；上游 error 帧 / 非 SSE JSON 错误均捕获；关闭弹窗 AbortController 中止；菜单项 + 行内 IconBolt 双入口 |
