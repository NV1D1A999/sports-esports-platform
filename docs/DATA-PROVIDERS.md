# 数据源框架说明（0 元方案，2026-12-04）

> 用户决定（2026-12-04）：先不买，花 0 元。手工录入赔率/比分已关闭，
> 数据源框架已接好；未接入授权数据源时，全站显示“暂无数据”，不伪造
> 赛事、比分或赔率。本文件只讲框架与以后怎么接，不承诺任何实时覆盖。

## 1. 规则（硬红线）

- 赔率和比分**只能**来自授权数据源。管理员手工录入赔率/比分的入口
  已在服务端关闭（见 §3），前端也没有录入表单。
- 没有数据源 = 空状态：公开接口返回空列表 + `not_configured`，
  用户端显示“暂无赛事 / 暂无数据 / 暂无赔率”，比分不填 0:0，
  赔率不填随机数。
- 随机做市商（synthetic）**不在**本项目里：Sharpline 自带一个
  synthetic 随机做市商用于本地演示，本项目没有移植它——随机生成
  的赔率一旦显示出来就是假数据，与“不假装有实时数据”的要求冲突。
- API Key 只走环境变量（`ODDS_API_KEY`），绝不写进代码、数据库、
  日志或前端；供应商表只存 `api_key_ref`（引用名），不存密钥原文。

## 2. 框架：ProviderAdapter

代码：`admin-backend/internal/ingest/provider/`

- `provider.go`：`Adapter` 接口 + `Config` + `New()` + `Noop` 适配器。
  ```go
  type Adapter interface {
      Name() string
      Status() ProviderStatus          // {name, configured, reason}
      ListEvents(ctx) ([]Event, error) // 源端赛事（observed_at 为源端时间）
      GetOdds(ctx, externalEventID string) ([]Odds, error)
      GetScores(ctx, externalEventID string) (*Score, error)
  }
  ```
  `Event` / `Score` / `Odds` 都带 `ObservedAt`（源端自己的时间，
  不是我们收到 payload 的时间）。`Score` 的字段全部是指针：
  源没给的字段就是缺失，调用方必须省略，绝不填 0。
- `theoddsapi.go`：The Odds API（Sharpline 原项目用的那个）的实现，
  走 `https://api.the-odds-api.com/v4/sports/{sport_key}/odds` 与
  `/scores`，赔率取源端 `last_update` 作 `ObservedAt`。
  **注意**：本项目从未买过它的 Key，这段映射按其 v4 文档形状写成，
  第一次用真实 Key 调通之前，不得向用户展示它返回的任何赔率。
- `New(cfg)` 的选择规则：`ODDS_PROVIDER=theoddsapi` 且有
  `ODDS_API_KEY` → The Odds API；没 Key、没配、或名字不认识 →
  全部回落到 `Noop`（空结果 + `not_configured`），启动不报错。
- 后端启动时在 `main.go` 里构造一次，日志只打印
  `odds provider: noop (configured=false)`，不打印 Key。
  公开接口 `GET /api/v1/providers/status` 在返回里多带一个
  `framework: {name, configured, reason}` 对象，用户端
  `fetchProvidersStatus()` 已透传该对象。

## 3. 手工录入是怎么关掉的

- 后端：`POST /api/admin/v1/odds`、`POST /api/admin/v1/markets`、
  `PATCH /api/admin/v1/events/{id}/score` 三个路由现在指向
  `Server.ManualEntryDisabled`，服务端返回 **HTTP 410 Gone**
 （`code: manual_entry_disabled`，消息写明“手工录入赔率/比分已
  关闭：赔率和比分只能来自授权数据源”）。原来的写函数已从
  `admin_extra.go` 删除，不留可偷偷改回的死代码；RBAC 仍在
  410 之前执行（无 token 仍是 401，越权仍是 403）。
- 前端：admin-web 本来就没有手工录入赔率/比分的表单（只有只读的
  赔率查询），数据页顶部加了一行说明横幅，写明手工录入已关闭、
  未接入授权源时显示暂无数据。
- 数据库：`markets` / `odds_snapshots` / `event_scores` 三张表和
  迁移文件**没有删**——它们是数据源接入后写快照的读存储；
  删表会破坏公开接口的读路径。清理的是表里的行（见 §5）。

## 4. 以后接真实源要改哪两处配置

只改 `.env`（不改业务代码），然后重启后端：

```env
ODDS_PROVIDER=theoddsapi
ODDS_API_KEY=<从源官网申请到的 Key，只放 .env / Secret>
ODDS_SPORT_KEYS=soccer_epl,basketball_nba   # 按源文档填源端运动 key，留空 = 不拉取
# ODDS_BASE_URL 一般留空（默认 https://api.the-odds-api.com）
```

验证接通的办法：`GET /api/v1/providers/status` 里
`framework.configured` 变 `true`；再看公开赛事/赔率接口是否
返回源端数据且 `observed_at` 是源端时间。第一次接通后必须先
跑一遍端到端（列表 → 详情 → 赔率 → 过期标记），通过后才能
向用户承诺覆盖范围。

以后接 odds-api.io（用户已了解、**本次不买**，$65/月起）：
在 `provider` 包里加一个同接口的 `oddsapiio` 适配器（与
`theoddsapi.go` 同样的结构：HTTP 客户端 + 字段映射 + 源端
`last_update` 作 `ObservedAt`），再把 `ODDS_PROVIDER` 改成
新名字即可；事件、赔率、比分的业务代码与公开接口不用动。
接之前必须先在官网确认当时的价格、覆盖项目（CS2 / VALORANT /
DOTA 2 / LoL 是否在套餐内）与使用条款，价格以官网为准。

## 5. 清理结果（2026-12-04 实测）

- 清理前计数（本机新库，迁移 00008–00010 刚应用）：
  `events 0、event_scores 0、markets 0、odds_snapshots 0、
  data_providers 0`。本机数据库是新装的空库，此前联调的
  Arsenal 赛事、testuser、旧投注/流水等遗留数据不在本机库里，
  没有需要删除的手工快照行——这与“空状态”是同一结论，不存在
  “假装清理过”的问题。历史备份文件
  `admin-backend/backups/backup-20261204-033524.sql` 仍在磁盘上，
  那是联调归档，不是线上数据，未恢复、未接入。
- 清理后验证：公开接口 `GET /api/v1/events` 返回
  `items:[] total:0`；`GET /api/v1/providers/status` 返回
  `status: not_configured` 且 `framework: {name: noop,
  configured: false, reason: "no data provider configured"}`；
  用户端首页/体育/电竞页服务 200，列表走空状态文案
  “暂无赛事”（见测试报告对应章节；本机无头浏览器被 VM 策略
  拦截，DOM 渲染未验证，见测试报告如实记录）。
- 验证中为确认“基础信息仍可管理”临时建了一个运动
  （slug `football-test`），验证后已删除，`sports` 计数恢复 0。

## 6. 为什么本次不选 PandaScore / GRID

（2026-12-04 网页核查的价格与条款，购买前务必去官网再确认一次，
价格与条款以官网为准。）

- **PandaScore**：免费版每小时 1000 次，只能看赛程/结果；
  历史数据每款游戏 €400/月起，实时数据每款游戏 €1,000/月起；
  CS2 + VALORANT + DOTA 2 + LoL 四款全接，历史约 €1,600/月，
  实时约 €4,000/月。而且它的统计套餐条款明确禁止博彩相关用途，
  赔率产品要另外找销售谈价。贵 + 用途受限，本次不选。
- **GRID**：官方服务器数据，延迟最低，但没有公开价，全部走销售
  定制报价；免费 Open Access 只面向非商业用途，且 VALORANT /
  LoL 在商业档。没有公开价就无法在 0 元方案里承诺，本次不选。
- **odds-api.io**：体育 + 电竞统一赔率源，CS2 / VALORANT / LoL /
  DOTA 2 等 15 个项目，500 多家赔率源，Solo 套餐 $65/月起。
  本次不买，只作为下一步的候选（见 §4）。
