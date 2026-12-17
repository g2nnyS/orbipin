export type Lang = "en" | "zh";

function detectLang(): Lang {
  const primary =
    (typeof navigator !== "undefined" && navigator.languages && navigator.languages[0]) ||
    (typeof navigator !== "undefined" ? navigator.language : "") ||
    "en";
  return primary.toLowerCase().startsWith("zh") ? "zh" : "en";
}

export const lang: Lang = detectLang();

const zh: Record<string, string> = {
  // Common
  "Loading…": "加载中…",
  Retry: "重试",
  Refresh: "刷新",
  Cancel: "取消",
  Save: "保存",
  Saved: "已保存",
  Delete: "删除",
  Done: "完成",
  Copy: "复制",
  Copied: "已复制",
  Close: "关闭",
  "Filter by type": "按类型筛选",
  "Filter by program": "按程序筛选",
  Create: "创建",
  Name: "名称",
  Status: "状态",
  Updated: "更新时间",
  Program: "程序",
  Version: "版本",
  Type: "类型",
  Message: "消息",
  Time: "时间",
  Level: "级别",
  "Cannot reach server": "无法连接服务器",
  "Admin token required": "需要管理员 Token",
  Unauthorized: "未授权",
  "Something went wrong": "出现错误",
  "Pairing code is invalid or expired": "配对码无效或已过期",
  "Program is disabled": "程序已停用",
  "Surface has ended": "卡片已结束",
  "Surface is not active": "卡片未处于活跃状态",
  "Program not found": "未找到程序",
  "Device not found": "未找到设备",

  // Time
  "just now": "刚刚",
  "in <1 min": "不到 1 分钟后",
  "{n}m ago": "{n} 分钟前",
  "in {n}m": "{n} 分钟后",
  "{n}h ago": "{n} 小时前",
  "in {n}h": "{n} 小时后",
  "{n}d ago": "{n} 天前",
  "in {n}d": "{n} 天后",

  // Trigger summaries
  "every {n}s": "每 {n} 秒",
  "every {n}m": "每 {n} 分钟",
  "every {n}h": "每 {n} 小时",
  "every {n}d": "每 {n} 天",
  "action {id}": "动作 {id}",

  // Shell
  Programs: "程序",
  Surfaces: "卡片",
  Devices: "设备",
  Events: "事件",
  Settings: "设置",
  Live: "实时",
  Reconnecting: "重连中",
  Light: "浅色",
  Dark: "深色",
  "Switch to light mode": "切换到浅色模式",
  "Switch to dark mode": "切换到深色模式",
  "Light mode": "浅色模式",
  "Dark mode": "深色模式",
  "Sign out": "退出登录",
  "Toggle theme": "切换主题",
  Primary: "主导航",
  "Connecting…": "连接中…",

  // Login
  "Admin token": "管理员 Token",
  "Stored in {path} on first start.": "首次启动时写入 {path}。",
  "Enter an admin token": "请输入管理员 Token",
  Connect: "连接",
  "Checking…": "验证中…",

  // Programs
  "No programs": "暂无程序",
  Triggers: "触发条件",
  "Last run": "最近执行",
  Enabled: "已启用",
  Disabled: "已停用",
  manual: "手动",
  "Last run unavailable": "无法读取最近执行",

  // Program detail
  "Back to programs": "返回程序",
  Load: "载入",
  Versions: "版本",
  "Recent activity": "最近执行",
  "No runs yet": "暂无执行记录",
  Details: "详情",
  Created: "创建时间",
  Permissions: "权限",
  "Allowed hosts": "允许访问的主机",
  Secrets: "凭据",
  State: "状态",
  "Delete program": "删除程序",
  "Delete {name}?": "删除 {name}？",
  "Its active surfaces will be ended and pending jobs cancelled.": "其活跃卡片将被结束，待执行任务会被取消。",
  Run: "运行",
  "Run queued": "已加入执行队列",
  "Loaded v{version}": "已载入 v{version}",
  Source: "源码",
  "Triggers must be a JSON array": "触发条件必须是 JSON 数组",
  "Invalid triggers JSON": "触发条件 JSON 无效",
  "Program enabled": "启用程序",
  "Webhook URL": "Webhook 地址",

  // Surfaces
  Active: "活跃",
  Ended: "已结束",
  All: "全部",
  "No surfaces": "暂无卡片",
  "Select a surface": "选择一张卡片",
  Title: "标题",
  Presentations: "展示形式",
  Direct: "直接发布",
  Widget: "小组件",
  "Live Activity": "实时活动",
  Small: "小号",
  Medium: "中号",
  Large: "大号",
  "Extra Large": "超大号",
  "Lock Screen": "锁屏",
  Circular: "圆形",
  Rectangular: "矩形",
  Inline: "单行",
  Minimal: "极简",
  Compact: "紧凑",
  Expanded: "展开",
  "Menu Bar": "菜单栏",
  "Preview size": "预览尺寸",
  "Status filter": "状态筛选",
  End: "结束",
  "End {title}?": "结束 {title}？",
  "The surface will disappear from devices.": "卡片将从设备上移除。",
  "End surface": "结束卡片",
  Expires: "过期时间",
  "Ended at": "结束时间",
  Empty: "空白",

  // Devices
  "Pair device": "配对设备",
  "No devices": "暂无设备",
  Device: "设备",
  Push: "推送",
  Paired: "配对时间",
  Actions: "操作",
  Revoked: "已吊销",
  Online: "在线",
  "Offline · {time}": "离线 · {time}",
  "Never seen": "从未连接",
  App: "App",
  "{label} push": "{label} 推送",
  "Enter this code in the OrbiPin app.": "在 OrbiPin App 中输入此配对码。",
  "Expires in {time}": "{time} 后过期",
  "Generating…": "生成中…",
  "Server URL": "服务器地址",
  "New code": "新配对码",
  "Pairing code": "配对码",
  "Rename {name}": "重命名 {name}",
  "Rename device": "重命名设备",
  "Revoke {name}?": "吊销 {name}？",
  "The device token stops working immediately.": "设备 Token 会立即失效。",
  Revoke: "吊销",
  Rename: "重命名",

  // Events
  "All types": "全部类型",
  "All programs": "全部程序",
  Paused: "已暂停",
  "No events": "暂无事件",
  Expand: "展开",
  info: "信息",
  warn: "警告",
  error: "错误",

  // Settings
  Server: "服务器",
  "Public URL": "公开地址",
  Configured: "已配置",
  "Not configured": "未配置",
  "Program timeout": "程序超时",
  "Memory limit": "内存上限",
  "Live Activity limit": "实时活动上限",
  "Agent tokens": "Agent Token",
  "Create token": "创建 Token",
  "No tokens": "暂无 Token",
  Kind: "类型",
  Valid: "有效",
  "Create agent token": "创建 Agent Token",
  "Shown once.": "仅显示一次。",
  "Data source credentials": "数据源凭据",
  Value: "值",
  "Use letters, digits and underscores": "仅使用字母、数字和下划线",
  "Value is required": "请输入值",
  "No credentials": "暂无凭据",
  "Delete {name}": "删除 {name}",
  "Programs using it will receive null.": "使用它的程序会得到 null。",
  "Agent skill": "Agent Skill",
  "Skill URL": "Skill 地址",
  "Requests using this token will be rejected.": "使用该 Token 的请求将被拒绝。",
};

export function setDocumentLang() {
  if (typeof document !== "undefined") {
    document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
  }
}

export function t(en: string, vars?: Record<string, string | number>): string {
  const template = lang === "zh" ? (zh[en] ?? en) : en;
  if (!vars) return template;
  return template.replace(/\{(\w+)\}/g, (_, key: string) => String(vars[key] ?? ""));
}
