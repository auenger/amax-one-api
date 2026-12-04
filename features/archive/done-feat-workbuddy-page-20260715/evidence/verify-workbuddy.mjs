// WorkBuddy 核心逻辑单元验证：直接加载源文件 scripts.js，验证 5 个 Gherkin 场景的配置/脚本生成逻辑
import fs from 'fs';

const SCRIPTS = '/Users/ryan/mycode/aihub-workbuddy-page/aihub/web/web/src/views/WorkBuddy/scripts.js';
const ORIGIN = 'https://modelhub.example.com';

// mock window.location.origin（源文件 buildModelConfig 依赖），其余原样加载源码
let src = fs.readFileSync(SCRIPTS, 'utf8');
src = `globalThis.window = { location: { origin: ${JSON.stringify(ORIGIN)} } };\n` + src;
const tmpFile = '/tmp/_wb_scripts.mjs';
fs.writeFileSync(tmpFile, src);

const m = await import('file://' + tmpFile);
const { buildModelConfig, buildMacScript, buildWinScript } = m;

const results = [];
const assert = (cond, msg) => results.push({ ok: !!cond, msg });

// === 场景 2/3：buildModelConfig 字段（spec 模型配置对象格式）===
const config = buildModelConfig('MiniMax-M3', 'abc123KEY');
assert(config.id === 'MiniMax-M3', 'S2/S3: id = 模型名');
assert(config.name === 'MiniMax-M3', 'S2/S3: name = 模型名');
assert(config.vendor === 'Custom', 'S2: vendor = Custom');
assert(config.url === `${ORIGIN}/v1/chat/completions`, 'S2: url = 站点 + /v1/chat/completions');
assert(config.apiKey === 'sk-abc123KEY', 'S2: apiKey = sk- + key');
assert(config.supportsToolCall === true, '默认 supportsToolCall=true');
assert(config.supportsImages === true, '默认 supportsImages=true');
assert(config.supportsReasoning === false, '默认 supportsReasoning=false');
assert(config.useCustomProtocol === false, '默认 useCustomProtocol=false');
assert(config.maxInputTokens === 262144, '默认 maxInputTokens=262144');
assert(config.maxOutputTokens === 65536, '默认 maxOutputTokens=65536');

// 场景 3：模型名可编辑 → id/name 同步
const config2 = buildModelConfig('glm-4.7', 'abc123KEY');
assert(config2.id === 'glm-4.7' && config2.name === 'glm-4.7', 'S3: 模型名改为 glm-4.7 时 id/name 同步');
assert(config2.url === config.url && config2.apiKey === config.apiKey, 'S3: 改名不影响 url/apiKey');

// === 场景 1：macOS 脚本 ===
const mac = buildMacScript(config);
const expected = JSON.stringify(config);
assert(mac.includes('TARGET_DIR="$HOME/.workbuddy"') && mac.includes('TARGET_FILE="$TARGET_DIR/models.json"'), 'S1: mac 目标路径 $HOME/.workbuddy/models.json');
assert(mac.includes('mkdir -p "$TARGET_DIR"'), 'S1: mac 目录不存在则创建');
assert(mac.includes(expected), 'S1: mac 脚本内嵌模型配置');
assert(mac.includes('python3'), 'S1: mac 用 python3 合并');
assert(mac.includes("'PYEOF'"), 'S1: mac here-doc 变量隔离（命令行展开，程序体字面）');
assert(/get\('id'\)/.test(mac) && /get\('id'\)/.test(mac), 'S1: mac 按 id 去重');
assert(mac.includes('重启 WorkBuddy'), 'S1: mac 末尾提示重启');
assert(mac.includes('[%s]'), 'S1: mac 文件不存在写入 [ <配置> ] 数组');

// === 场景 5：Windows 脚本 ===
const win = buildWinScript(config);
assert(win.includes('USERPROFILE'), 'S5: win 目标路径用 USERPROFILE');
assert(win.includes('.workbuddy'), 'S5: win .workbuddy 目录');
assert(win.includes('New-Item -ItemType Directory'), 'S5: win 目录不存在则创建');
assert(win.includes(expected), 'S5: win 脚本内嵌模型配置');
assert(win.includes('ConvertFrom-Json'), 'S5: win ConvertFrom-Json 读取');
assert(win.includes('ConvertTo-Json'), 'S5: win ConvertTo-Json 写回');
assert(win.includes('Where-Object'), 'S5: win Where-Object 去重');
assert(win.includes('$_.id -ne $NewObj.id'), 'S5: win 按 id 去重（同 id 覆盖）');
assert(win.includes('重启 WorkBuddy'), 'S5: win 末尾提示重启');

// 一致性：两脚本共用同一 config 对象（单一来源）
assert(mac.includes(expected) && win.includes(expected), '一致性: 脚本与复制配置共用同一 config 对象');

const passed = results.filter((r) => r.ok).length;
const failed = results.filter((r) => !r.ok);
console.log(`\n==== 核心逻辑验证: ${passed}/${results.length} 通过 ====`);
if (failed.length) {
  console.log('失败项:');
  failed.forEach((r) => console.log('  ✗ ' + r.msg));
} else {
  console.log('全部通过 ✓');
}

console.log('\n---- buildModelConfig 样例 ----');
console.log(JSON.stringify(config, null, 2));
console.log('\n---- macOS 脚本样例 ----');
console.log(mac);
console.log('\n---- Windows 脚本样例 ----');
console.log(win);

fs.unlinkSync(tmpFile);
process.exit(failed.length ? 1 : 0);
