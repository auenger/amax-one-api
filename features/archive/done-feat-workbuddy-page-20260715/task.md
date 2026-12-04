# Tasks: feat-workbuddy-page

## Task Breakdown

### 1. 自定义 Icon 组件
- [x] 新增 `aihub/web/web/src/ui-component/WorkBuddyLogo.jsx`，封装用户提供的 SVG，接受 `size`/`sx` props
- [x] 验证组件能作为菜单 icon 被侧边栏渲染（兼容 tabler icon 用法）

### 2. 菜单与路由注册
- [x] `menu-items/panel.js`：在 `children` 新增 WorkBuddy 菜单项（建议置于「令牌」附近），icon 指向 WorkBuddyLogo
- [x] `routes/MainRoutes.js`：`lazy` + `Loadable` 引入 `views/WorkBuddy`，注册 `path: 'workbuddy'`

### 3. 页面骨架与配置生成逻辑
- [x] 新建 `views/WorkBuddy/index.js`，页面标题 + logo + 简介
- [x] 配置区：令牌下拉（`API.get('/api/token/?p=0')`）+ 模型名输入框（默认 `MiniMax-M3`，受控）
- [x] 实时预览生成的 `url`（`window.location.origin + /v1/chat/completions`）与 `apiKey`（`sk-` + key）
- [x] 实现 `buildModelConfig()` 单一配置生成函数（三模块共用，位于 `views/WorkBuddy/scripts.js`）
- [x] 未选令牌时禁用下载/复制按钮并提示

### 4. 模块1 · 脚本一键写入
- [x] macOS `.sh` 脚本模板：操作 `$HOME/.workbuddy/models.json`，不存在创建，存在则按 `id` 去重合并（python3），末尾提示重启
- [x] Windows `.ps1` 脚本模板：操作 `%USERPROFILE%\.workbuddy\models.json`，PowerShell 合并去重，末尾提示重启
- [x] 脚本内容动态内嵌当前令牌/模型名/站点地址，Blob 下载（复用 `downloadTextAsFile`）
- [x] macOS / Windows 两张下载卡片（参照 Download 页样式，OS 自动推荐）

### 5. 模块2 · 一键复制配置
- [x] 单块卡片展示生成的模型 JSON（代码块）
- [x] 「复制」按钮调用 `utils/common.js` 的 `copy()`，成功反馈

### 6. 模块3 · 手动修改说明
- [x] 说明 `~/.workbuddy/models.json` 路径（mac/Win 各自写法）
- [x] JSON 数组结构 + 各字段含义表 + 填写示例
- [x] 提示修改后需手动重启 WorkBuddy

### 7. 构建与自测
- [x] 前端构建验证通过（`npm run build`，WorkBuddy 相关 chunk 正常产出，import/JSX 无误）
- [ ] `cd aihub && ./rebuild.sh` 完整重建（前端 + Go embed）— 待 verify
- [ ] 本地访问 `/panel/workbuddy`，逐模块走查（选令牌 → 下载脚本 → 复制配置 → 查看说明）— 待 verify

## Progress Log
| Date | Progress | Notes |
|------|----------|-------|
| 2026-07-15 | 需求文档创建完成 | spec/task/checklist 就绪，待进入实现 |
| 2026-07-15 | 实现完成（任务 1–6） | 5 个文件：WorkBuddyLogo.jsx（新）、panel.js（改）、MainRoutes.js（改）、views/WorkBuddy/scripts.js（新）、views/WorkBuddy/index.js（新）；前端 build 验证通过；worktree git 状态干净 |
