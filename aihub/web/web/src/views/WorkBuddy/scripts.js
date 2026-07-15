// WorkBuddy 配置与脚本生成
// 单一来源：buildModelConfig 生成模型对象，供「下载脚本 / 复制配置 / 手动说明」三模块共用；
// buildMacScript / buildWinScript 把该对象内嵌进对应平台的写入脚本。
//
// 注意：模型名（id/name）默认 MiniMax-M3，建议使用字母/数字/连字符，避免单引号等特殊字符，
// 否则可能破坏脚本中内嵌的 JSON 字面量。

// 生成单个模型配置对象（写入 ~/.workbuddy/models.json 数组的单个元素）
export const buildModelConfig = (modelName, tokenKey) => ({
  id: modelName,
  name: modelName,
  vendor: 'Custom',
  url: `${window.location.origin}/v1/chat/completions`,
  apiKey: `sk-${tokenKey}`,
  supportsToolCall: true,
  supportsImages: true,
  supportsReasoning: false,
  useCustomProtocol: false,
  maxInputTokens: 262144,
  maxOutputTokens: 65536
});

// macOS bash 脚本：操作 $HOME/.workbuddy/models.json
// - 目录/文件不存在则创建并写入 [ <配置> ]
// - 文件已存在则用 python3（macOS 自带）读取、按 id 去重（同 id 覆盖）、写回，结果始终是合法 JSON 数组
export const buildMacScript = (config) => {
  const json = JSON.stringify(config);
  return `#!/bin/bash
# WorkBuddy 模型配置自动写入脚本 (macOS)
# 由 ModelHub WorkBuddy 页面生成

CONFIG_JSON='${json}'
TARGET_DIR="$HOME/.workbuddy"
TARGET_FILE="$TARGET_DIR/models.json"

mkdir -p "$TARGET_DIR"

if [ ! -f "$TARGET_FILE" ]; then
  printf '[%s]\\n' "$CONFIG_JSON" > "$TARGET_FILE"
else
  python3 - "$TARGET_FILE" "$CONFIG_JSON" <<'PYEOF'
import json, sys
target, config_json = sys.argv[1], sys.argv[2]
try:
    with open(target, 'r') as f:
        arr = json.load(f)
except Exception:
    arr = []
if not isinstance(arr, list):
    arr = []
new = json.loads(config_json)
arr = [x for x in arr if x.get('id') != new.get('id')]
arr.append(new)
with open(target, 'w') as f:
    json.dump(arr, f, indent=2, ensure_ascii=False)
PYEOF
fi

echo "已写入 WorkBuddy 模型配置: $TARGET_FILE"
echo "请重启 WorkBuddy 使配置生效。"
`;
};

// Windows PowerShell 脚本：操作 %USERPROFILE%\\.workbuddy\\models.json
// - 目录/文件不存在则创建并写入 @( <配置> )
// - 文件已存在则 ConvertFrom-Json 读取、按 id 去重（同 id 覆盖）、写回，结果始终是合法 JSON 数组
export const buildWinScript = (config) => {
  const json = JSON.stringify(config);
  return `# WorkBuddy 模型配置自动写入脚本 (Windows)
# 由 ModelHub WorkBuddy 页面生成

$ConfigJson = @'
${json}
'@

$TargetDir = Join-Path $env:USERPROFILE ".workbuddy"
$TargetFile = Join-Path $TargetDir "models.json"

if (-not (Test-Path $TargetDir)) {
    New-Item -ItemType Directory -Path $TargetDir -Force | Out-Null
}

$NewObj = $ConfigJson | ConvertFrom-Json

if (-not (Test-Path $TargetFile)) {
    @($NewObj) | ConvertTo-Json -Depth 10 | Set-Content -Path $TargetFile -Encoding UTF8
} else {
    $existing = Get-Content -Path $TargetFile -Raw | ConvertFrom-Json
    if ($null -eq $existing) {
        $existing = @()
    } elseif ($existing -isnot [System.Array]) {
        $existing = @($existing)
    }
    $filtered = @($existing | Where-Object { $_.id -ne $NewObj.id })
    $filtered += $NewObj
    $filtered | ConvertTo-Json -Depth 10 | Set-Content -Path $TargetFile -Encoding UTF8
}

Write-Host "已写入 WorkBuddy 模型配置: $TargetFile"
Write-Host "请重启 WorkBuddy 使配置生效。"
`;
};
