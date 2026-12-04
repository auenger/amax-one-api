# Feature: feat-workbuddy-page WorkBuddy 兼容配置页

## Basic Information
- **ID**: feat-workbuddy-page
- **Name**: WorkBuddy 兼容配置页
- **Priority**: 60
- **Size**: M
- **Dependencies**: none
- **Parent**: null
- **Children**: none
- **Created**: 2026-07-15

## Description

在前端新增一个名为 **WorkBuddy** 的独立页面，帮助用户把本平台（ModelHub）的模型接入到 **WorkBuddy** 桌面客户端。WorkBuddy 通过本地配置文件 `~/.workbuddy/models.json`（一个 JSON 数组）管理自定义模型，本页面围绕"生成该配置"提供三种递进的使用方式（按自动化程度从高到低）：

1. **脚本一键写入**（自动）：下载 macOS / Windows 脚本，运行后自动找到（或创建）`~/.workbuddy/models.json`，把基于当前用户令牌生成的模型配置追加进数组。
2. **一键复制配置**（半自动）：单独一块展示生成的单个模型 JSON 对象，用户复制后粘贴到 WorkBuddy（由 WorkBuddy 写入配置文件），改完手动重启 WorkBuddy。
3. **手动修改说明**（手动）：图文说明 `~/.workbuddy/models.json` 的结构、各字段含义与填写方式，供进阶用户自行编辑。

三个模块共享同一套**配置生成逻辑**：基于「用户选择的令牌 + 可编辑的模型名 + 当前站点地址」生成模型对象。

### 模型配置对象格式（写入 models.json 数组的单个元素）

```json
{
  "id": "<模型名>",
  "name": "<模型名>",
  "vendor": "Custom",
  "url": "<window.location.origin>/v1/chat/completions",
  "apiKey": "sk-<选中令牌的 key>",
  "supportsToolCall": true,
  "supportsImages": true,
  "supportsReasoning": false,
  "useCustomProtocol": false,
  "maxInputTokens": 262144,
  "maxOutputTokens": 65536
}
```

字段说明：
- `id` / `name` — 模型名称，二者相同，默认 `MiniMax-M3`，用户可在页面修改
- `vendor` — 固定 `"Custom"`
- `url` — 当前站点地址 + `/v1/chat/completions`（动态，随部署环境自适应）
- `apiKey` — `sk-` + 选中令牌的 key（参照本平台 cc-switch 导入的做法）
- 其余能力开关与 token 上限为固定默认值（见上）

### 关键决策点（已与需求方确认）
- **URL 来源**：采用**当前站点地址** `window.location.origin + '/v1/chat/completions'`（而非写死 `http://119.119.126.112:3000/...`），保证换部署环境后仍可用。示例地址仅为需求方当前部署的值。
- **参数生成方式**：页面顶部提供配置区——下拉选择已有令牌自动带出 `apiKey`，模型名默认 `MiniMax-M3` 且可编辑。脚本与复制的 JSON 均基于这套配置动态生成。

## User Value Points

1. **WorkBuddy 接入** — 让 WorkBuddy 桌面客户端能用上本平台的模型，通过自动脚本 / 半自动复制 / 手动说明三条路径覆盖不同用户。三种方式服务于同一个目标，按用户价值计为 **1 个价值点**，以三个展示模块呈现。

## Context Analysis

### Reference Code
- `aihub/web/web/src/menu-items/panel.js` — 菜单项配置，在 `children` 数组新增一项即可注册菜单（含 icon）
- `aihub/web/web/src/routes/MainRoutes.js` — 主路由，`lazy` + `Loadable` 引入页面组件，并在 `children` 注册 `path`
- `aihub/web/web/src/views/Download/index.js` — 脚本/安装包下载页范式（OS 检测、卡片式下载入口）
- `aihub/web/web/src/views/Token/index.js` — 令牌列表加载逻辑（`API.get('/api/token/?p=...')`）
- `aihub/web/web/src/views/Token/component/TableRow.js` — cc-switch 导入参考：`window.location.origin` 作站点地址、`'sk-' + item.key` 作 apiKey
- `aihub/web/web/src/utils/common.js` — `copy()` 工具函数（复制到剪贴板）

### Related Documents
- WorkBuddy 为外部桌面客户端，自定义模型存于本地 `~/.workbuddy/models.json`（JSON 数组）

### Related Features
- feat-ccswitch-import（已归档）— 同类"把平台令牌导入第三方客户端"需求，配置生成与站点地址取值方式直接复用其范式

## Technical Solution

### 1. 自定义 Icon 组件
用户提供了专属 SVG logo（紫色圆角背景 + 白色图案）。创建一个 React 组件包装该 SVG，作为菜单 icon 与页面内 logo：
- 新增 `aihub/web/web/src/ui-component/WorkBuddyLogo.jsx`（或并入页面文件），导出一个接受 `size`/`sx` 等 props 的组件，内部返回给定 SVG（`width`/`height` 由 props 控制）
- 菜单 icon 渲染约定需兼容：参照 `menu-items/panel.js` 中 tabler icon 的用法（`icon: SomeComponent`），确保自定义组件能被侧边栏正常渲染（必要时调整 viewBox/默认尺寸）

### 2. 菜单注册（`menu-items/panel.js`）
在 `children` 中新增一项，建议放在「令牌」附近（基于令牌接入）：
```js
{
  id: 'workbuddy',
  title: 'WorkBuddy',
  type: 'item',
  url: '/panel/workbuddy',
  icon: WorkBuddyLogo,
  breadcrumbs: false
}
```

### 3. 路由注册（`routes/MainRoutes.js`）
```js
const WorkBuddy = Loadable(lazy(() => import('views/WorkBuddy')));
// ...
{ path: 'workbuddy', element: <WorkBuddy /> }
```

### 4. 页面实现（`views/WorkBuddy/index.js`）

**页面结构（自上而下）：**
- 顶部：页面标题 + WorkBuddy logo + 简介
- **配置区**（驱动下方所有模块）：
  - 令牌下拉：`API.get('/api/token/?p=0')` 拉取用户令牌，选中后取 `key`
  - 模型名输入框：默认 `MiniMax-M3`，受控
  - 实时展示将生成的 `url`（`window.location.origin + '/v1/chat/completions'`）与 `apiKey`（`sk-` + key）
  - 未选令牌时，模块1/2 的下载与复制按钮禁用并提示
- **模块1 · 脚本一键写入**：macOS / Windows 两张卡片，点击下载对应脚本
- **模块2 · 一键复制配置**：一块卡片，展示单个模型 JSON（可折叠/代码块），「复制」按钮调用 `copy()`
- **模块3 · 手动修改说明**：说明 `~/.workbuddy/models.json` 路径、JSON 数组结构、各字段含义与填写示例

**配置生成函数**（单一来源，供三模块共用）：
```js
const buildModelConfig = () => ({
  id: modelName,
  name: modelName,
  vendor: 'Custom',
  url: `${window.location.origin}/v1/chat/completions`,
  apiKey: `sk-${selectedToken.key}`,
  supportsToolCall: true,
  supportsImages: true,
  supportsReasoning: false,
  useCustomProtocol: false,
  maxInputTokens: 262144,
  maxOutputTokens: 65536
});
```

### 5. 脚本生成（模块1，动态内嵌配置）

脚本内容由当前选中的令牌/模型名/站点地址动态拼装，通过 Blob + `URL.createObjectURL` 触发下载（不依赖后端静态文件）。

**macOS（`.sh`，bash）逻辑：**
- 目标文件 `$HOME/.workbuddy/models.json`，目录不存在则 `mkdir -p`
- 内嵌单条模型配置（here-string / JSON 字面量）
- 文件不存在 → 写入 `[ <配置> ]`
- 文件存在 → 用 `python3`（macOS 自带）读取现有数组、追加（按 `id` 去重，已存在则覆盖该项）、写回，保证仍是合法 JSON 数组
- 末尾提示「请重启 WorkBuddy」

**Windows（`.ps1`，PowerShell）逻辑：**
- 目标文件 `$env:USERPROFILE\.workbuddy\models.json`，目录不存在则 `New-Item -ItemType Directory`
- 文件不存在 → `@( $newObj ) | ConvertTo-Json -Depth 10 | Set-Content`
- 文件存在 → `Get-Content | ConvertFrom-Json`，按 `id` 去重合并后写回
- 末尾提示「请重启 WorkBuddy」

> 说明：脚本"去重"行为（按 `id` 覆盖 vs 直接追加）按需求"作为数组填充进去"理解为：若已存在同 `id` 模型则更新，否则追加——避免重复条目。

### 6. 构建验证
前端改动后必须 `cd aihub && ./rebuild.sh`（前端构建 + 产物拷贝 + Go 编译，go:embed 嵌入）。

## Acceptance Criteria (Gherkin)

### User Story
作为用户，我希望有一个 WorkBuddy 页面，能基于我自己的令牌快速生成 WorkBuddy 所需的模型配置，并能选择下载脚本自动写入、一键复制或手动编辑，从而在 WorkBuddy 客户端中使用本平台的模型。

### Scenarios (Given/When/Then)

**Scenario 1: 选令牌并下载 macOS 脚本，自动写入配置**
```gherkin
Given 用户已登录并进入 /panel/workbuddy 页面
And 配置区的令牌下拉已加载该用户的令牌列表
When 用户选择某个令牌，并点击「macOS 脚本」下载
Then 浏览器下载一个 .sh 脚本文件
And 脚本内容内嵌了基于该令牌生成的模型配置（url 为当前站点地址、apiKey 为 sk-<key>、模型名默认 MiniMax-M3）
And 脚本在 macOS 上运行后会创建/更新 ~/.workbuddy/models.json，且文件是合法 JSON 数组并包含该配置
```

**Scenario 2: 一键复制配置（模块2）**
```gherkin
Given 用户在 WorkBuddy 页面已选择令牌
When 用户点击「复制配置」按钮
Then 单个模型 JSON 对象被复制到剪贴板
And 该对象字段值与配置区当前选择一致（vendor 为 Custom、url 为当前站点 + /v1/chat/completions、apiKey 为 sk-<key>）
```

**Scenario 3: 模型名可编辑**
```gherkin
Given 用户已选择令牌
When 用户将模型名输入框从 MiniMax-M3 改为其它名称
Then 模块1 脚本与模块2 复制的配置中 id 与 name 同步更新为该名称
```

**Scenario 4: 未选令牌时的防护**
```gherkin
Given 用户进入 WorkBuddy 页面但尚未选择令牌
Then 脚本下载与复制配置按钮处于禁用状态
And 给出"请先选择令牌"的提示
```

**Scenario 5: Windows 脚本路径正确**
```gherkin
Given 用户使用 Windows
When 用户下载并运行 PowerShell 脚本
Then 脚本操作的目标文件为 %USERPROFILE%\.workbuddy\models.json
And 文件为合法 JSON 数组并包含该配置
```

### UI/Interaction Checkpoints
- 菜单出现「WorkBuddy」项，icon 为用户提供的 SVG logo
- 页面顶部配置区：令牌下拉 + 模型名输入 + 实时预览 url/apiKey
- 三个模块分区清晰，各自带 WorkBuddy logo 或对应标识
- 模块1 区分 macOS / Windows 两张下载卡片
- 模块2 代码块带「复制」按钮，复制成功有反馈（toast/snackbar）
- 模块3 为可读说明文档（路径、字段表、示例）

### General Checklist
- [ ] 纯前端实现，无后端改动（令牌列表复用现有 `/api/token/` 接口）
- [ ] url 用 `window.location.origin` 动态生成，不写死 IP
- [ ] 脚本与复制内容基于同一配置生成函数，保证一致
- [ ] 菜单 icon 自定义 SVG 组件能被侧边栏正常渲染
- [ ] 前端改动后执行 `./rebuild.sh` 重新构建并嵌入

---

## Merge Record

- **Completed**: 2026-07-15
- **Feature Branch**: feature/workbuddy-page
- **Feature Commit**: 01365b2
- **Merge Commit**: f3da7b2
- **Merged To**: main
- **Archive Tag**: feat-workbuddy-page-20260715
- **Conflicts**: none（主仓库 main 的未提交改动与本 feature 文件无重叠，merge 零冲突）
- **Verification**: PASS（5/5 Gherkin 场景；前端 build 通过；核心逻辑单元 31/31；macOS 脚本端到端实证）— 详见 evidence/verification-report.md
- **Stats**: 1 commit, 5 files changed (+477)
