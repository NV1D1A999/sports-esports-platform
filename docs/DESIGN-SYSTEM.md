# 设计系统 — BETBOOM 风格用户端

> 只参考 BETBOOM / RAYBET 的设计语言（深色底、圆角卡片、两队对阵、赔率按钮），
> 不复制它们的 Logo、商标、专有素材和原始代码。本项目无自有 Logo，
> 应用图标为深海军蓝底 + 亮蓝圆点占位，正式图标待设计替换。

## 1. Token 单一来源

`design/tokens.json` 是唯一来源。admin-web 的 `tailwind.config.js` 与
user-web 的 `tailwind.config.js` / `src/design/tokens.ts` 的颜色值必须与它一致；
改颜色只改 `design/tokens.json`，再同步两端配置。

| Token | 值 | 用途 |
| --- | --- | --- |
| `color.bg` | `#05070D` | 主背景（最深） |
| `color.surface` | `#0B0D12` | 页面底 |
| `color.card` | `#121A2E` | 赛事卡片（深海军蓝） |
| `color.card2` | `#16223A` | 卡片内 raised 面（赔率按钮、头像） |
| `color.line` | `#1E2A44` | 边框 / 分隔线 |
| `color.brand` | `#2E7DFF` | 主强调色（亮蓝）：主按钮、选中态、链接 |
| `color.brand2` | `#3B82F6` | 主强调色 hover |
| `color.violet` | `#8B5CF6` | 次要强调色（紫）：少量点缀、虚拟积分提示条 |
| `color.text` | `#F2F4F8` | 主文字（浅灰白） |
| `color.text2` | `#B4BAC6` | 次要文字 |
| `color.muted` | `#9AA6BC` | 辅助文字 |
| `color.odds` | `#5AA2FF` | 赔率数字（蓝色） |
| `color.ok` | `#22C55E` | 有效 / 成功 |
| `color.warn` | `#F59E0B` | 过期提示 |
| `color.danger` | `#EF4444` | 进行中角标 / 危险操作 |

与 Sharpline 的 Instrument Dark 的区别：Sharpline 用青/琥珀表示价格涨跌、
绿只表示钱；本项目按任务书用蓝色表示赔率、用红表示进行中、用紫作点缀，
不沿用 Sharpline 的涨跌色约定。

## 2. 字体

系统字体栈（不引入外部字体，避免首屏阻塞与隐私外发）：
`ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC",
"Hiragino Sans GB", "Microsoft YaHei", sans-serif`。

- 标题 20 / 16，加粗；正文 14；辅助 12；微文 11。
- 数字（比分、赔率、倒计时、积分）一律 `tabular-nums` 等宽数字，避免跳动。

## 3. 圆角与间距

- 卡片圆角 12px（`radius.card`），大卡片 16px，小控件 8px，胶囊 999px。
- 页面左右边距 16px，卡片间距 12px，底部导航高 64px + iOS 安全区。
- 容器最大宽：手机全宽，桌面居中 max-w-2xl（~768px）。

## 4. 图标

统一简约线性图标：inline SVG，描边 1.8，圆角端点，`src/components/icons.tsx`。
不用 emoji 作图标，不用第三方图标字体。底部导航 5 个图标：
比赛（奖杯）、电竞（手柄）、模拟记录（积分符号）、客服（对话气泡）、我的（用户）。

## 5. 动效

- 页面切换 / 选中态过渡 150–220ms（`motion.fast 150ms / base 180ms / slow 220ms`），
  缓动 `cubic-bezier(0.2, 0, 0, 1)`。
- 选中赔率：蓝色边框 + `brand/20` 背景；未选中：`line` 边框 + `card2` 背景。
- `prefers-reduced-motion: reduce` 时过渡基本关闭。

## 6. 组件规范

| 组件 | 规范 |
| --- | --- |
| 赛事卡片 `EventCard` | 联赛行（图标+联赛名+状态角标）→ 两队行（Logo/首字占位 + 队名 + 比分）→ 倒计时/无比分提示 → 电竞地图比分（与全场比分分离）→ 赔率按钮（最多 3 个，仅展示接口返回的）→ 更新时间 + 过期提示 |
| 空状态 `EmptyState` | 图标 + 标题 + 说明 + 可选重试按钮；无数据时只显示空状态，不展示虚构内容 |
| 数据源徽标 `DataSourceBadge` | 已连接（绿）/ 未配置（琥珀）/ 不可达（红）/ 未授权（紫），如实反映状态 |
| 底部导航 `BottomNav` | 固定 5 入口，当前项亮蓝，`env(safe-area-inset-bottom)` 留白 |
| 筛选 `EventList` | 状态 Tab（全部/进行中/即将开始/已结束）+ 今日/明日/日期/联赛/国家/收藏；联赛与国家选项从接口数据派生，不写死 |

## 7. 数据诚实规则（组件级）

- 比分、赔率、联赛名、队名、Logo 任一字段缺失，只是不渲染该字段或显示“—”/“暂无”，
  绝不用 `0`、随机数或写死假球队填充。
- 赔率 `observed_at` 超 10 分钟显示“已过期”（与 admin-backend 规则一致）。
- 收藏存 localStorage，仅本机有效；未登录时“我的”页显示未登录态。
