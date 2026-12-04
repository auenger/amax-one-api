// 生成 macOS 脚本到文件，供 bash 端到端执行
import fs from 'fs';
const SCRIPTS = '/Users/ryan/mycode/aihub-workbuddy-page/aihub/web/web/src/views/WorkBuddy/scripts.js';
let src = fs.readFileSync(SCRIPTS, 'utf8');
src = `globalThis.window = { location: { origin: 'https://modelhub.example.com' } };\n` + src;
fs.writeFileSync('/tmp/_wb.mjs', src);
const m = await import('file:///tmp/_wb.mjs');
const config = m.buildModelConfig('MiniMax-M3', 'realkey999');
fs.writeFileSync('/tmp/wb_mac.sh', m.buildMacScript(config));
fs.writeFileSync('/tmp/wb_mac2.sh', m.buildMacScript(m.buildModelConfig('glm-4.7', 'realkey999')));
fs.unlinkSync('/tmp/_wb.mjs');
console.log('mac 脚本已生成: /tmp/wb_mac.sh (MiniMax-M3), /tmp/wb_mac2.sh (glm-4.7)');
