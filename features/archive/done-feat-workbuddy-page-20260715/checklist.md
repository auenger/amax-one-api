# Checklist: feat-workbuddy-page

## Completion Checklist

### Development
- [x] 所有 task.md 任务完成（任务 1–6 全部完成；任务 7 前端构建验证通过，完整 rebuild + 浏览器走查待运行时）
- [x] 代码自测通过（前端 build + 核心逻辑单元 31/31 + macOS 脚本端到端执行）

### Code Quality
- [x] 遵循项目前端约定：MUI 5 + 函数组件 + hooks + JSX，无新 UI 库
- [x] 配置生成单一来源（`buildModelConfig()`），三模块共用，无重复拼装
- [x] 自定义 SVG icon 组件兼容菜单渲染约定（接受 `size`/`stroke`，NavItem `<Icon stroke size>` 调用兼容）

### Correctness
- [x] url 用 `window.location.origin` 动态生成，未写死 IP
- [x] apiKey 为 `sk-` + 选中令牌 key
- [x] vendor 固定 `Custom`，其余能力开关与 token 上限按 spec 默认值
- [x] 脚本操作 `~/.workbuddy/models.json`：不存在则创建、存在则按 id 去重合并，结果为合法 JSON 数组（端到端实证）
- [x] 未选令牌时下载/复制按钮禁用并提示（`ready` + `disabled` + Alert）

### Testing
- [x] 5 个 Gherkin 场景全部 PASS（构建 + 单元 31/31 + macOS 端到端 + 代码分析；浏览器 E2E 因环境无 Playwright 未执行，详见 evidence/verification-report.md）

### Documentation
- [x] spec.md Technical Solution 已填写
- [x] task.md 进度日志更新

### Build
- [x] 前端构建成功（`npm run build`，WorkBuddy chunk 正常产出）
- [ ] 执行 `cd aihub && ./rebuild.sh` 完整重建（前端 + Go embed）— 待 complete / 运行时
- [ ] 页面在 `/panel/workbuddy` 浏览器实际访问 — 待运行时环境

---

## Verification Record

- **Date**: 2026-07-15
- **Mode**: `--auto-fix`
- **Status**: PASS（5/5 Gherkin 场景通过）
- **Evidence**: `evidence/verification-report.md`、`evidence/verify-workbuddy.mjs`、`evidence/wb_e2e.mjs`
- **Result Summary**:
  - 前端构建：成功
  - 核心逻辑单元验证：31/31 通过
  - macOS 脚本端到端执行：创建合法 JSON 数组 ✓ / 同 id 去重 ✓ / 不同 id 追加 ✓
  - UI 交互（禁用态、受控输入）：代码分析确认正确
- **已知限制**: 无 Playwright 环境，浏览器 E2E 未执行；以自动化验证替代手动点击。建议运行时环境做最终浏览器走查。
