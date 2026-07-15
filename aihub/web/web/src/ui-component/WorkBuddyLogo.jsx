import { Box } from '@mui/material';

// WorkBuddy 专属 logo：紫色圆角背景 + 白色对话气泡（三个点代表对话/协作）
// 兼容侧边栏菜单 icon 约定（NavItem 渲染为 <Icon stroke={1.5} size="1.3rem" />），
// 接受 size / stroke 等 props，size 同时控制宽高。
const WorkBuddyLogo = ({ size = '1.3rem', stroke, sx, ...rest }) => (
  <Box
    component="span"
    sx={{
      display: 'inline-flex',
      alignItems: 'center',
      justifyContent: 'center',
      width: size,
      height: size,
      lineHeight: 0,
      ...sx
    }}
    {...rest}
  >
    <svg viewBox="0 0 48 48" width="100%" height="100%" style={{ display: 'block' }}>
      <rect x="0" y="0" width="48" height="48" rx="11" fill="#7C3AED" />
      <path
        d="M13 14 H31 A5 5 0 0 1 36 19 V27 A5 5 0 0 1 31 32 H23 L16 38 V32 H13 A5 5 0 0 1 8 27 V19 A5 5 0 0 1 13 14 Z"
        fill="#FFFFFF"
      />
      <circle cx="16" cy="23" r="2.2" fill="#7C3AED" />
      <circle cx="22" cy="23" r="2.2" fill="#7C3AED" />
      <circle cx="28" cy="23" r="2.2" fill="#7C3AED" />
    </svg>
  </Box>
);

export default WorkBuddyLogo;
