import { useState, useRef, useEffect } from "react";
import {
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Button,
  Select,
  MenuItem,
  TextField,
  Box,
  Typography,
  IconButton,
  InputLabel,
  FormControl,
  CircularProgress,
  Stack,
} from "@mui/material";
import { IconSend, IconX } from "@tabler/icons-react";

// ChannelTestPlayground：渠道单测对话窗
// 消费 feat-channel-test-stream-api 提供的 POST /api/channel/test/:id/chat 流式端点，
// 用 fetch + getReader 解析 SSE data: 帧逐字渲染上游响应。
const ChannelTestPlayground = ({ open, onClose, channel }) => {
  const models =
    channel && channel.models
      ? String(channel.models)
          .split(",")
          .map((m) => m.trim())
          .filter(Boolean)
      : [];

  const [model, setModel] = useState("");
  const [prompt, setPrompt] = useState("");
  const [responseText, setResponseText] = useState("");
  const [loading, setLoading] = useState(false);
  const [elapsed, setElapsed] = useState(null);
  const [error, setError] = useState("");
  const abortRef = useRef(null);
  const responseEndRef = useRef(null);

  // 打开/切换渠道时重置状态，模型默认选第一个
  useEffect(() => {
    if (open && channel) {
      setModel(models[0] || "");
      setPrompt("");
      setResponseText("");
      setElapsed(null);
      setError("");
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, channel && channel.id]);

  // 响应区自动滚动到底部
  useEffect(() => {
    responseEndRef.current && responseEndRef.current.scrollIntoView({ behavior: "smooth" });
  }, [responseText]);

  const handleClose = () => {
    // 关闭弹窗时中止进行中的流式请求
    if (abortRef.current) {
      abortRef.current.abort();
      abortRef.current = null;
    }
    setLoading(false);
    onClose();
  };

  const handleSend = async () => {
    if (!channel) return;
    if (!model) {
      setError("请选择模型");
      return;
    }
    const userPrompt = prompt.trim() || "你好";
    setError("");
    setResponseText("");
    setElapsed(null);
    setLoading(true);

    const controller = new AbortController();
    abortRef.current = controller;
    const startTs = performance.now();

    try {
      const res = await fetch(`/api/channel/test/${channel.id}/chat`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          model,
          messages: [{ role: "user", content: userPrompt }],
          stream: true,
        }),
        signal: controller.signal,
      });

      const contentType = res.headers.get("content-type") || "";

      // 非 SSE 响应：后端在禁用/不存在/参数错误时返回 JSON {success,message}
      if (!contentType.includes("text/event-stream")) {
        const text = await res.text();
        let msg = text || `未收到流式响应（HTTP ${res.status}）`;
        try {
          const data = JSON.parse(text);
          msg = data.message || (data.error && data.error.message) || text;
        } catch {
          /* keep raw text */
        }
        setError(msg);
        return;
      }

      const reader = res.body.getReader();
      const decoder = new TextDecoder("utf-8");
      let buffer = "";
      let acc = "";

      // eslint-disable-next-line no-constant-condition
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const lines = buffer.split("\n");
        buffer = lines.pop(); // 保留最后一段未结束的行
        for (const raw of lines) {
          const line = raw.trim();
          if (!line.startsWith("data:")) continue;
          const payload = line.slice(5).trim();
          if (payload === "" || payload === "[DONE]") continue;
          try {
            const obj = JSON.parse(payload);
            // 上游错误以 data: {"error":{...}} 帧透出
            if (obj && obj.error) {
              setError((obj.error.message || "上游错误") + "");
              continue;
            }
            const delta = obj && obj.choices && obj.choices[0] && obj.choices[0].delta;
            if (delta && delta.content) {
              acc += delta.content;
              setResponseText(acc);
            }
          } catch {
            /* 忽略 keep-alive 等非 JSON 行 */
          }
        }
      }
      setElapsed(((performance.now() - startTs) / 1000).toFixed(2));
    } catch (e) {
      if (e && e.name === "AbortError") {
        // 用户关闭/中止，静默处理
      } else {
        setError((e && e.message) || "请求异常");
      }
    } finally {
      setLoading(false);
      abortRef.current = null;
    }
  };

  return (
    <Dialog open={open} onClose={handleClose} fullWidth maxWidth="md">
      <DialogTitle
        sx={{ display: "flex", justifyContent: "space-between", alignItems: "center", pr: 1 }}
      >
        <span>
          渠道测试 · {channel && channel.name}（#{channel && channel.id}）
        </span>
        <IconButton onClick={handleClose} size="small">
          <IconX />
        </IconButton>
      </DialogTitle>
      <DialogContent dividers>
        <Stack spacing={2}>
          <FormControl fullWidth size="small">
            <InputLabel>模型</InputLabel>
            <Select value={model} label="模型" onChange={(e) => setModel(e.target.value)}>
              {models.map((m) => (
                <MenuItem key={m} value={m}>
                  {m}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <TextField
            multiline
            minRows={2}
            maxRows={5}
            fullWidth
            size="small"
            placeholder="输入测试 prompt（留空使用默认问候）"
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
          />
          <Box
            sx={{
              minHeight: 180,
              maxHeight: 320,
              overflow: "auto",
              p: 1.5,
              borderRadius: 1,
              bgcolor: "action.hover",
              whiteSpace: "pre-wrap",
              wordBreak: "break-word",
              fontSize: "0.875rem",
            }}
          >
            {responseText || (
              <Typography variant="body2" color="text.secondary">
                {loading ? "等待上游响应…" : "响应内容将在此处流式显示"}
              </Typography>
            )}
            <div ref={responseEndRef} />
          </Box>
          {error && (
            <Typography variant="body2" color="error.main">
              错误：{error}
            </Typography>
          )}
        </Stack>
      </DialogContent>
      <DialogActions sx={{ justifyContent: "space-between", px: 3 }}>
        <Typography variant="caption" color="text.secondary">
          {loading ? (
            <>
              <CircularProgress size={12} sx={{ mr: 1, verticalAlign: "middle" }} />
              测试中…
            </>
          ) : elapsed !== null ? (
            `耗时 ${elapsed} 秒`
          ) : (
            "—"
          )}
        </Typography>
        <Box>
          <Button onClick={handleClose} sx={{ mr: 1 }}>
            关闭
          </Button>
          <Button
            variant="contained"
            onClick={handleSend}
            disabled={loading || !channel}
            startIcon={loading ? <CircularProgress size={16} color="inherit" /> : <IconSend />}
          >
            {loading ? "测试中" : "发送"}
          </Button>
        </Box>
      </DialogActions>
    </Dialog>
  );
};

export default ChannelTestPlayground;
