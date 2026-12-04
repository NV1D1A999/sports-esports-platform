# 用户端 user-web

BETBOOM 风格体育电竞平台的用户端（手机端优先，桌面也适配）：
赛事信息展示与虚拟积分模拟。只参考 BETBOOM / RAYBET 的设计语言，
不复制它们的 Logo、商标、专有素材和原始代码。

## 启动

```sh
cd user-web
cp .env.example .env   # 先不填 NEXT_PUBLIC_USER_API_BASE，页面即为空状态
npm install            # 已有 node_modules 时可跳过
npm run dev            # http://localhost:3000
npm run build          # 生产构建
npm run typecheck      # tsc --noEmit
```

## 如何接 admin-api（重要：先读完再接）

当前 admin-backend 只提供管理员专用接口 `/api/admin/v1`（需管理员 JWT + RBAC），
用户端绝不直接调用它。

**Phase 3/4/5 已交付（2026-12-04）**：公开接口 `/api/v1` 已实现，见
admin-backend README 的“公开接口 `/api/v1`”一节与 `docs/TEST-REPORT.md`
第三、四、五阶段补充。用户端按下面规则接：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/v1/events?kind=&status=&date=&league=&q=&sport=&region=` | 赛事列表，空表返回空；`status`：live\|upcoming\|ended |
| GET | `/api/v1/events/{id}` | 赛事详情（含赔率、比分、主要数据、历史记录） |
| GET | `/api/v1/events/{id}/odds` | 赔率快照（`observed_at` 超 10 分钟标过期） |
| GET | `/api/v1/leagues`、`/api/v1/providers/status`、`/api/v1/ws-status` | 联赛 / 供应商状态 / WS 状态（`not_connected`，不伪造） |
| POST | `/api/v1/auth/register`、`/auth/login`、`/auth/refresh`、`/auth/forgot-password`、`/auth/reset-password` | 用户账户（与管理员登录完全分开） |
| GET/PATCH | `/api/v1/me`、`/api/v1/me/devices`、`/api/v1/me/favorites` | 资料 / 登录设备 / 收藏 |
| GET/POST | `/api/v1/sim/wallet`、`/sim/ledger`、`/sim/bets`、`/sim/stats` | 虚拟积分（只关联 events/markets，不碰现金） |

接通后在 `.env` 里设置 `NEXT_PUBLIC_USER_API_BASE=https://<公开接口域名>`，
`src/lib/api.ts` 会自动请求，返回空表即显示空状态。公开接口必须是只读的，
不得暴露管理员 token、密钥或写操作；赔率、比分字段缺失时前端不显示该字段。
实时更新走真实 API 轮询 30 秒（`EventList` 与详情页），页面明示
“WebSocket：未连接（轮询更新）”。

## 空状态说明

- `NEXT_PUBLIC_USER_API_BASE` 未配置 / 接口不可达 / 返回非 2xx 时，
  所有列表页显示“暂无赛事 / 暂无数据”，并在页面顶部用徽标如实标明数据源状态
  （未配置数据源 / 数据源不可达 / 未授权）。
- 比分缺失不显示 `0:0`，赔率缺失不显示该赔率按钮，不用随机数填充。
- 赔率 `observed_at` 超过 10 分钟显示“已过期”。
- 后端不提供 WebSocket 服务时，状态页如实显示未连接，不伪造实时连接。
- 收藏：登录后同步到服务端（`/api/v1/me/favorites`），未登录只存本机 localStorage。
- “我的”页已接通注册/登录/退出/改密/找回密码、头像、昵称、语言设置、收藏、
  登录设备；模拟记录页已接通钱包/流水/投注/盈亏统计；详情页可模拟投注
  （赔率以后端最新快照为准）。找回密码邮件通道未配置，接口如实返回
  `mail_sent:false`。

## 页面清单

| 路由 | 内容 | 状态 |
| --- | --- | --- |
| `/` | 首页：体育/电竞切换 + 状态 Tab + 筛选 + 赛事卡片 | 已接公开接口，真实渲染已验证 |
| `/sports` | 体育：足球、NBA、CBA、国际篮球、网球、排球、乒乓球、羽毛球、冰球 | 已接公开接口 |
| `/esports` | 电竞：CS2、VALORANT、DOTA 2、英雄联盟 | 已接公开接口 |
| `/events/[id]` | 赛事详情：全场 / 主要数据 / 历史记录 / 比赛详情 + 模拟投注 | 已接公开接口，真实渲染已验证 |
| `/simulated` | 模拟记录：虚拟积分余额、盈亏统计、流水、模拟投注历史 | 已接公开接口，登录态真实渲染已验证 |
| `/support` | 客服反馈入口 | 骨架完成，待工单接口 |
| `/me` | 我的：注册/登录、头像、昵称、语言设置、收藏、登录设备、改密、退出 | 已接公开接口，登录态真实渲染已验证 |

## 多语言与 PWA

- 文案全部走 `src/i18n/dict.ts`（zh / en），组件里不硬编码文案；
  语言切换在顶栏与“我的”页，存在 localStorage。
- PWA：`src/app/manifest.ts` + `public/manifest.webmanifest`（由 Next 生成）、
  `public/sw.js`（仅缓存应用壳静态资源，页面与 API 一律走网络，避免过期数据被当成实时数据）、
  `public/icons/` 占位图标（深海军蓝底 + 亮蓝圆点，正式图标待设计替换）。
  Android Chrome 用“添加到主屏幕”，iPhone Safari 用分享菜单“添加到主屏幕”。

## 设计系统

见 `docs/DESIGN-SYSTEM.md`。Token 单一来源是项目根目录 `design/tokens.json`，
与 admin-web 的配色值一致；改颜色只改那里。

## 构建与验证结果（2026-12-04 实测，第二阶段）

- `npx tsc --noEmit`：通过（0 错误；中途曾报 TS2802，系旧 `tsconfig.tsbuildinfo` 缓存，删除后消失）。
- `npm run build`（Next.js 15.5.29）：通过，10 个页面全部生成，首屏 JS 约 103–117 kB。
  路由：`/`、`/sports`、`/esports`、`/events/[id]`、`/simulated`、`/support`、`/me`、`/manifest.webmanifest`。
- 生产服务实测（`npm run start`，端口 3100，未配置 `NEXT_PUBLIC_USER_API_BASE`）：
  7 个页面 + manifest + 图标 + sw.js 全部 200；首页、体育页渲染“暂无赛事”与数据源状态徽标
  （未配置数据源）；模拟页显示虚拟积分余额“—”与空流水；全站无写死球队、比分、赔率
  （grep Arsenal/Chelsea/皇马/湖人 0 命中）。
- 详情页空状态为客户端渲染：首屏先显示“正在加载赛事…”，请求返回 `not_configured` 后
  显示“暂无该赛事数据”，与首页行为一致。
- 语言切换（zh/en）已实现（Context + localStorage），未做自动化测试，需在浏览器中手动验证。
- 未验证：iPhone Safari / Android Chrome 真机“添加到主屏幕”安装流程
  （仅验证了 manifest 与图标返回 200）；找回密码邮件发送（无邮件通道）；
  真实授权数据源接入（比分/赔率目前只来自管理员手工录入的快照）。

## 构建与验证结果（2026-12-04 实测，第三、四、五阶段）

- `npx tsc --noEmit`：通过；`npm run build`：通过，10 个页面全部生成，
  首屏 JS 约 103–120 kB。
- 生产服务实测（`npm run start`，端口 3001，
  `NEXT_PUBLIC_USER_API_BASE=http://127.0.0.1:8080`）：7 个页面 + manifest
  全部 200。
- 真实无头浏览器渲染（CDP + dump-dom）：首页渲染出联调遗留的 Arsenal 赛事
  与“已连接”徽标、“实时更新：轮询 30 秒 · WebSocket：未连接（轮询更新）”
  及供应商行；详情页对无比分行赛事显示“暂无比分”（不填 0:0），赔率 1.90
  + 来源 + “已过期”；登录态我的页渲染昵称/邮箱/登录设备/收藏，
  模拟记录页渲染余额 900、盈亏统计与投注记录。详见
  `docs/TEST-REPORT.md` 第三、四、五阶段补充。E2E 脚本
  `/tmp/itest/p3e2e.sh`：77 项全部通过，测试数据已清理、计数恢复基线。
