import { useState, useEffect, useMemo } from 'react';
import {
  Grid,
  Stack,
  Box,
  Typography,
  TextField,
  MenuItem,
  Button,
  Alert,
  Chip,
  Autocomplete,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableRow,
  Paper
} from '@mui/material';
import MainCard from 'ui-component/cards/MainCard';
import WorkBuddyLogo from 'ui-component/WorkBuddyLogo';
import { API } from 'utils/api';
import { showError, copy, downloadTextAsFile } from 'utils/common';
import { buildModelConfig, buildMacScript, buildWinScript } from './scripts';
import { IconBrandApple, IconBrandWindows, IconCopy, IconDownload } from '@tabler/icons-react';

const DEFAULT_MODEL = 'MiniMax-M3';

// 字段含义表（模块 3）
const FIELD_DOCS = [
  ['id / name', '模型名称，二者相同。可自定义为实际要用的模型名（如 glm-4.7）'],
  ['vendor', '固定填 "Custom"'],
  ['url', '本平台地址 + /v1/chat/completions（配置区自动生成）'],
  ['apiKey', 'sk- + 你的令牌 key（配置区自动生成）'],
  ['supportsToolCall', '是否支持工具调用，默认 true'],
  ['supportsImages', '是否支持图片输入，默认 true'],
  ['supportsReasoning', '是否为推理模型，默认 false'],
  ['useCustomProtocol', '是否使用自定义协议，默认 false'],
  ['maxInputTokens', '最大输入 token，默认 262144'],
  ['maxOutputTokens', '最大输出 token，默认 65536']
];

function detectOS() {
  const ua = navigator.userAgent;
  if (ua.includes('Mac')) return 'mac';
  if (ua.includes('Windows')) return 'win';
  return 'unknown';
}

const CodeBlock = ({ children }) => (
  <Box
    component="pre"
    sx={{
      m: 0,
      p: 2,
      bgcolor: (theme) => (theme.palette.mode === 'dark' ? '#0d1117' : '#f6f8fa'),
      color: (theme) => (theme.palette.mode === 'dark' ? '#e6edf3' : 'text.primary'),
      borderRadius: 1,
      border: '1px solid',
      borderColor: 'divider',
      fontFamily: 'ui-monospace, Menlo, Consolas, monospace',
      fontSize: 13,
      lineHeight: 1.6,
      overflow: 'auto',
      whiteSpace: 'pre-wrap',
      wordBreak: 'break-all'
    }}
  >
    {children}
  </Box>
);

export default function WorkBuddy() {
  const [tokens, setTokens] = useState([]);
  const [modelOptions, setModelOptions] = useState([]);
  const [loading, setLoading] = useState(true);
  const [tokenKey, setTokenKey] = useState('');
  const [modelName, setModelName] = useState(DEFAULT_MODEL);
  const os = detectOS();

  useEffect(() => {
    const load = async () => {
      try {
        // 并行加载令牌列表与当前用户渠道可用模型（用于模型名下拉）
        const [tokenRes, modelsRes] = await Promise.allSettled([API.get('/api/token/?p=0'), API.get('/api/user/available_models')]);
        if (tokenRes.status === 'fulfilled') {
          const { success, message, data } = tokenRes.value.data;
          if (success) {
            setTokens(Array.isArray(data) ? data : []);
          } else {
            showError(message);
          }
        }
        if (modelsRes.status === 'fulfilled') {
          const { success, data } = modelsRes.value.data;
          if (success && Array.isArray(data)) {
            setModelOptions(data);
          }
        }
      } catch (e) {
        showError(e);
      } finally {
        setLoading(false);
      }
    };
    load();
  }, []);

  const origin = window.location.origin;
  const url = `${origin}/v1/chat/completions`;
  const apiKey = tokenKey ? `sk-${tokenKey}` : '';

  // 单一配置来源，供三模块共用
  const modelConfig = useMemo(() => buildModelConfig(modelName.trim() || DEFAULT_MODEL, tokenKey), [modelName, tokenKey]);
  const configJson = useMemo(() => JSON.stringify(modelConfig, null, 2), [modelConfig]);

  // 未选令牌 / 模型名为空时禁用下载与复制
  const ready = !!tokenKey && !!modelName.trim();

  // 模块 2：复制时附带配置文件位置说明（mac/Win 路径 + JSON）
  const copyWithDesc = () => {
    if (!ready) return;
    const text = `配置文件位置：
macOS：~/.workbuddy/models.json
Windows：%USERPROFILE%\\.workbuddy\\models.json

该文件是一个 JSON 数组，每个元素描述一个自定义模型。请将以下配置添加到数组中：

${configJson}`;
    copy(text, '配置');
  };

  const scriptCards = [
    {
      id: 'mac',
      label: 'macOS',
      icon: <IconBrandApple size={40} />,
      hint: '下载后在「终端」运行：bash workbuddy-mac.sh',
      recommended: os === 'mac',
      fileName: 'workbuddy-mac.sh',
      onDownload: () => downloadTextAsFile(buildMacScript(modelConfig), 'workbuddy-mac.sh')
    },
    {
      id: 'win',
      label: 'Windows',
      icon: <IconBrandWindows size={40} />,
      hint: '下载后在 PowerShell 运行：.\\workbuddy-win.ps1',
      recommended: os === 'win',
      fileName: 'workbuddy-win.ps1',
      onDownload: () => downloadTextAsFile(buildWinScript(modelConfig), 'workbuddy-win.ps1')
    }
  ];

  return (
    <Box>
      <Stack spacing={3}>
        {/* 标题区 */}
        <Stack direction="row" alignItems="center" spacing={2}>
          <WorkBuddyLogo size={56} />
          <Box>
            <Typography variant="h3">WorkBuddy</Typography>
            <Typography variant="body2" color="text.secondary">
              把本平台的模型接入 WorkBuddy 桌面客户端。选择令牌后，按以下三种方式之一生成并写入配置。
            </Typography>
          </Box>
        </Stack>

        {/* 配置区（驱动下方所有模块） */}
        <MainCard title="配置" contentSX={{ p: 2.5 }}>
          <Grid container spacing={2} alignItems="center">
            <Grid item xs={12} md={6}>
              <TextField
                select
                fullWidth
                label="选择令牌"
                value={tokenKey}
                onChange={(e) => setTokenKey(e.target.value)}
                disabled={loading}
                helperText={loading ? '令牌加载中…' : '选择后将自动带出 apiKey'}
              >
                <MenuItem value="">
                  <em>请选择令牌</em>
                </MenuItem>
                {tokens.map((t) => (
                  <MenuItem key={t.id || t.key} value={t.key}>
                    {t.name || t.key}
                  </MenuItem>
                ))}
              </TextField>
            </Grid>
            <Grid item xs={12} md={6}>
              <Autocomplete
                fullWidth
                freeSolo
                options={modelOptions}
                inputValue={modelName}
                onInputChange={(event, val) => setModelName(val || '')}
                renderInput={(params) => (
                  <TextField {...params} label="模型名" helperText="可从渠道可用模型中选择，或手动输入（将作为 id 与 name）" />
                )}
              />
            </Grid>
          </Grid>

          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={3} sx={{ mt: 2 }} flexWrap="wrap">
            <Typography variant="body2" component="div">
              URL：<Box component="code" sx={{ fontFamily: 'monospace' }}>{url}</Box>
            </Typography>
            <Typography variant="body2" component="div">
              API Key：<Box component="code" sx={{ fontFamily: 'monospace' }}>{apiKey || '—'}</Box>
            </Typography>
          </Stack>

          {!ready && (
            <Alert severity="info" sx={{ mt: 2 }}>
              请先选择令牌并填写模型名，才能下载脚本或复制配置。
            </Alert>
          )}
        </MainCard>

        {/* 模块 1 · 脚本一键写入 */}
        <MainCard
          title={
            <Stack direction="row" alignItems="center" spacing={1}>
              <IconDownload size={20} />
              <span>模块 1 · 脚本一键写入（自动）</span>
            </Stack>
          }
          contentSX={{ p: 2.5 }}
        >
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            下载对应平台的脚本并在终端运行，会自动创建或更新 <code>~/.workbuddy/models.json</code>（已存在同 id 模型则覆盖，无需手动编辑）。
          </Typography>
          <Stack spacing={2}>
            {scriptCards.map((c) => (
              <Paper
                key={c.id}
                variant="outlined"
                sx={{
                  borderRadius: 2,
                  borderColor: c.recommended ? 'primary.main' : 'divider',
                  borderWidth: c.recommended ? 2 : 1,
                  position: 'relative',
                  transition: 'border-color 0.2s'
                }}
              >
                {c.recommended && (
                  <Chip label="推荐" color="primary" size="small" sx={{ position: 'absolute', top: 12, right: 12 }} />
                )}
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 3, py: 2.5, px: 2.5 }}>
                  <Box sx={{ color: 'primary.main', display: 'flex' }}>{c.icon}</Box>
                  <Box sx={{ flex: 1 }}>
                    <Typography variant="h5" fontWeight={500}>
                      {c.label}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {c.hint}
                    </Typography>
                  </Box>
                  <Button
                    variant={c.recommended ? 'contained' : 'outlined'}
                    size="large"
                    startIcon={<IconDownload size={18} />}
                    disabled={!ready}
                    onClick={c.onDownload}
                  >
                    下载脚本
                  </Button>
                </Box>
              </Paper>
            ))}
          </Stack>
        </MainCard>

        {/* 模块 2 · 一键复制配置 */}
        <MainCard
          title="模块 2 · 一键复制配置（半自动）"
          contentSX={{ p: 2.5 }}
          secondary={
            <Button variant="outlined" startIcon={<IconCopy size={18} />} disabled={!ready} onClick={copyWithDesc}>
              复制配置
            </Button>
          }
        >
          <Typography variant="body2" color="text.secondary" sx={{ mb: 1.5 }}>
            复制下面的单个模型 JSON，粘贴到 WorkBuddy（由 WorkBuddy 写入配置文件）后，手动重启 WorkBuddy 即可。
          </Typography>
          <CodeBlock>{configJson}</CodeBlock>
        </MainCard>

        {/* 模块 3 · 手动修改说明 */}
        <MainCard title="模块 3 · 手动修改说明（进阶）" contentSX={{ p: 2.5 }}>
          <Stack spacing={2.5}>
            <Box>
              <Typography variant="subtitle1" gutterBottom>
                配置文件位置
              </Typography>
              <Typography variant="body2">
                macOS：<code>~/.workbuddy/models.json</code>
              </Typography>
              <Typography variant="body2">
                Windows：<code>%USERPROFILE%\.workbuddy\models.json</code>
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                该文件是一个 JSON 数组，每个元素描述一个自定义模型。可手动创建或编辑。
              </Typography>
            </Box>

            <Box>
              <Typography variant="subtitle1" gutterBottom>
                字段含义
              </Typography>
              <TableContainer component={Paper} variant="outlined">
                <Table size="small">
                  <TableBody>
                    {FIELD_DOCS.map(([field, desc]) => (
                      <TableRow key={field}>
                        <TableCell sx={{ fontFamily: 'monospace', whiteSpace: 'nowrap', width: '30%' }}>{field}</TableCell>
                        <TableCell>{desc}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </TableContainer>
            </Box>

            <Box>
              <Typography variant="subtitle1" gutterBottom>
                完整示例（数组结构）
              </Typography>
              <CodeBlock>{`[
  {
    "id": "MiniMax-M3",
    "name": "MiniMax-M3",
    "vendor": "Custom",
    "url": "${url}",
    "apiKey": "sk-你的令牌key",
    "supportsToolCall": true,
    "supportsImages": true,
    "supportsReasoning": false,
    "useCustomProtocol": false,
    "maxInputTokens": 262144,
    "maxOutputTokens": 65536
  }
]`}</CodeBlock>
            </Box>

            <Alert severity="warning">修改配置文件后，需手动重启 WorkBuddy 才能使新配置生效。</Alert>
          </Stack>
        </MainCard>
      </Stack>
    </Box>
  );
}
