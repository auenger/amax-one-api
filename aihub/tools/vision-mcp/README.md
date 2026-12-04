# vision-mcp

把任意支持多模态的模型（GLM-5V、GPT-4o、Qwen-VL 等）包装成一个 **MCP 图片识别工具**，通过 MCP 协议给 Cursor、Claude Desktop 等 AI 编辑器/聊天工具用。

**特点**：

* ✅ **单二进制**，无 DB / 无 Redis / 无鉴权，纯转发。

* ✅ **双协议**：同时支持 OpenAI 兼容接口和 Anthropic 兼容接口。

* ✅ **极简镜像**：`FROM scratch` 构建，仅 3.6MB。

* ✅ 图片支持 URL 和 base64 data URI。

***

## 快速部署（推荐）

别人发给你 `vision-mcp-image.tar.gz` + `deploy/` 目录后：

```bash
# 1. 加载镜像
docker load < vision-mcp-image.tar.gz

# 2. 进入部署目录，配置上游
cd deploy/
cp .env.example .env
# 编辑 .env，填入你的 API Key 和模型
#   VISION_MCP_UPSTREAM_API_KEY=xxx
#   VISION_MCP_UPSTREAM_PROTOCOL=openai 或 anthropic
#   VISION_MCP_UPSTREAM_BASE_URL=...
#   VISION_MCP_UPSTREAM_MODEL=...

# 3. 启动
docker compose up -d

# 4. 查看日志
docker compose logs -f
```

### `.env` 配置示例

```ini
# --- 必填 ---
VISION_MCP_UPSTREAM_API_KEY=26516b3d52b0434ab8b3aa86d8d0e77a.Z3ABcRtHhnNb95kg

# --- 按你的模型修改 ---
VISION_MCP_UPSTREAM_PROTOCOL=anthropic
VISION_MCP_UPSTREAM_BASE_URL=https://open.bigmodel.cn/api/anthropic
VISION_MCP_UPSTREAM_MODEL=glm-5v-turbo

# --- 可选 ---
VISION_MCP_TOOL_NAME=vision_analyze
VISION_MCP_TOOL_SYSTEM_PROMPT=
VISION_MCP_TOOL_MAX_TOKENS=1024
```

> 常见配置组合：\
> \
> \
> \
> 提供商\
> protocol\
> base_url\
> model\
> \
> \
> \
> \
> 智谱（Anthropic 协议）\
> `anthropic`\
> `https://open.bigmodel.cn/api/anthropic`\
> `glm-5v-turbo`\
> \
> \
> 智谱（OpenAI 协议）\
> `openai`\
> `https://open.bigmodel.cn/api/paas/v4`\
> `glm-5v-turbo`\
> \
> \
> OpenAI\
> `openai`\
> `https://api.openai.com/v1`\
> `gpt-4o`\
> \
> \
> 通义千问\
> `openai`\
> `https://dashscope.aliyuncs.com/compatible-mode/v1`\
> `qwen-vl-max`

***

## 自己构建镜像包

需要本地有 Go 编译器 + Docker，不需要 Docker Hub 网络。

```bash
cd aihub/tools/vision-mcp

# 构建（交叉编译 → FROM scratch → docker save）
GOPROXY=https://goproxy.cn,direct GOSUMDB=off bash build.sh

# 产物在 bin/
ls -lh bin/vision-mcp-image.tar.gz
```

构建产物 `bin/vision-mcp-image.tar.gz` 只有 **~3.6MB**，可直接发给别人 `docker load` 部署。

***

## 客户端接入（MCP）

在 Cursor、Claude Desktop、Cherry Studio 等工具的 MCP 配置中添加 **Streamable HTTP** 类型 Server：

```text
http://<服务IP>:8088/mcp
```

无需任何鉴权 header 或 Token。

接入后编辑器会看到 `vision_analyze` 工具，调用时传两个参数：

| 参数       | 说明                       |
| -------- | ------------------------ |
| `image`  | 图片 URL 或 base64 data URI |
| `prompt` | 对图片的提问（如"这张图里有什么"）       |

### curl 验证

```bash
# initialize（协议握手）
curl -s -X POST http://localhost:8088/mcp -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}'

# tools/list（列出工具）
curl -s -X POST http://localhost:8088/mcp -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'

# tools/call（识别图片）
curl -s -X POST http://localhost:8088/mcp -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"vision_analyze","arguments":{"image":"https://www.google.com/images/branding/googlelogo/2x/googlelogo_color_272x92dp.png","prompt":"这是什么品牌的logo？用中文回答"}}}'
```

***

## 目录结构

```text
vision-mcp/
├── bin/vision-mcp-image.tar.gz   ← 部署产物（3.6MB）
├── deploy/
│   ├── docker-compose.yml        ← 部署编排
│   └── .env.example              ← 环境变量模板
├── build.sh                      ← 构建脚本（FROM scratch，无需网络）
├── Dockerfile                    ← 备选：多阶段构建（需 Docker Hub 通畅）
├── config.example.yaml           ← 本地直接运行时用
├── main.go
└── internal/
    ├── config/config.go
    ├── mcp/{protocol,transport}.go
    ├── tool/handler.go
    └── vision/relay.go
```

⠀