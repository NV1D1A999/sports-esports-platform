# Sharpline 源码审查报告 — 第一阶段

日期：2026-12-04
唯一技术基底：https://github.com/anpl1623/sharpline
审查方式：只读查看 README.md / LICENSE / DESIGN.md / CLAUDE.md / migrations 00001–00007 / internal 结构 / web 路由 / deploy/compose / docs/adr，未运行、未构建、未安装、未改动原仓库。

结论先说：Sharpline 可以作为底座，不用推倒重写。但它是一个以赔率为中心的模拟盘，不是按任务书做的体育+电竞赛事平台。缺的不是一个页面，是电竞数据模型、赛事详情统计、独立管理后台、多语言、PWA/底部导航这几大块。

## 0. 许可证

- MIT License，Copyright (c) 2026 Andrew Pleeter。
- 允许使用、复制、修改、分发，条件是保留原版权声明和许可声明。
- 后续所有衍生代码、部署文档里都要保留这段声明，不能去掉。

## 1. 原项目是什么

一句话：自托管、虚拟资金的实时体育赔率模拟平台，对标 FanDuel 的功能面，不是持牌博彩公司。

README 和 CLAUDE.md 第 0 节明确写了：
- 没有真钱流动，余额是 play-money；
- 没有 KYC、没有地理围栏、没有支付处理、没有资金托管；
- 没有牌照，也不申请，因为不涉及有价值的投注。

这正好符合本次任务书“只做虚拟积分模拟，不接真钱充值、下注、提现、兑换、托管”的红线。Openfront 不作为底座：用户已核对，它涉及真钱投注和支付模块，许可、认证仍是外部阻断项，本次不采用，也不在本项目里加真钱模块。

## 2. 已存在的功能

### 后端
- Go 1.26，单模块、6 个入口：ingest / pricer / stream / api / settle / migrate。
- 数据流：provider → ingest → Kafka → normalizer → pricer → Postgres/Redis → api/stream → 浏览器。
- ProviderAdapter 架构：ODDS_API_KEY 为空走内置 synthetic 随机做市商，有 Key 走 The Odds API，下游分不清是哪个源。这是本次要保留的核心。
- 赔率数学：internal/domain/odds，美式/十进制/分数/隐含概率互转，overround，4 种 devig（multiplicative / additive / power / Shin），无抽水公允价，EV%，Kelly，CLV，串关相关性调整。纯函数、零外部依赖，测试要求接近 100%。
- WebSocket 网关 internal/wsgw：订阅 event:{id} / market:{id} / league:{slug}，先快照后增量，单调序列号，断线重连、缺口重同步、单客户端背压溢出丢弃重同步，心跳和闲置回收。
- REST + OpenAPI：internal/httpapi/openapi.yaml 是单一事实来源，Go 类型和 TS 类型都从它生成，有 drift 检查。
- 认证：argon2id，JWT access + 可轮换 refresh token（含重用检测），可选 TOTP 2FA，自设限额（grant / stake / loss / session）。
- 投注与账本：bet slip 支持 straight / parlay / round robin / teaser，legs 记下单时价格，结算由 settle 消费结果源，双分录账本，每笔 stake / payout / void / adjustment 都是两行相加为零，余额是派生视图，不是可改字段。
- 定价信号：devig 公允价、+EV、套利、中间盘、steam 异动、CLV 跟踪。
- 平台：audit_log（Timescale hypertable，追加式）、feature_flags、market_suspensions（后台可暂停市场、手动结算）。

### 数据库（migrations 00001–00007，goose）
- 00001：Postgres 17 + TimescaleDB + pg_stat_statements，枚举用 TEXT + CHECK，不用原生 ENUM（为了可逆）。
- 00002：Sport → League → Event → Market → Selection + books，events/markets 有 observed_at（数据源时间）和 updated_at（行 bookkeeping）之分。
- 00003：prices 超表，价格不可变，新价就是新行。
- 00004：Timescale 策略。
- 00005：users / refresh_token_families / user_limits，无 KYC 字段、无出生日期、无支付工具、无地理字段（有意不做）。
- 00006：round_robins / wagers / legs / ledger_transactions / ledger_entries，account_balances 是视图。
- 00007：audit_log / feature_flags / market_suspensions。

### 前端
- Next.js 16 App Router，TypeScript strict，Tailwind v4，shadcn/ui，TanStack Query，Zustand，专用 WebSocket 客户端（抖动退避重连、序列缺口重同步、离线横幅）。
- 路由只有：/（落地+模拟声明）、/board、/board/[league]、/events/[eventId]、/login、/register。
- 首屏是服务端组件拉 REST 拿目录树，客户端订阅 WS 只做增量，不轮询。
- 设计系统 DESIGN.md：Instrument Dark，深黑底，价格变动用青/琥珀而不用绿/红（色盲安全轴），价格用 2px 衰减 rail 而不是整格闪烁，工程层用等宽字体状态栏（连接、序列号、订阅数、帧率、最新帧年龄、数据源）。
- 无障碍：价格是带可读名的表格格，每 5 秒批量播报一次变动数，prefers-reduced-motion 下改为瞬时切换。

### 部署与测试
- Docker Compose 全栈，Caddy 是唯一对外端口（:80/:443），其余服务只走内网；Go 用 distroless nonroot、只读根文件系统、cap_drop ALL；镜像按 digest 固定。
- Postgres 17 + TimescaleDB，Redis 7，Kafka KRaft（franz-go 纯 Go，保持 CGO_ENABLED=0），Flink SQL 是 phase 12 才有，默认关闭。
- Helm 是唯一 K8s 路径，Terraform 管 Kafka topic、Grafana、DNS；可观测性有 OTel、Prometheus、Grafana、Jaeger， headline SLO 是赔率陈旧度。
- 测试分层：赔率数学表驱动+属性测试，集成测试用 testcontainers 跑真 Postgres/Redis/Kafka，e2e 用 Playwright，负载用 Locust 目标单节点 1 万 WS 并发。Makefile 每个目标都是 docker 调用，主机只要求有容器运行时。

## 3. 缺少的功能（对照任务书）

### 赛事与数据模型
- 只有通用体育赔率目录，没有足球半场/红黄牌/角球/射门、篮球单节/加时这些详情字段；没有 teams / players / event_scores 的细化表。
- 没有电竞模型：没有 CS2 / VALORANT / DOTA 2 / LoL 的 BO1/BO3/BO5、当前地图、地图比分与全场比分分离、历史交锋字段。
- 唯一真实源是 The Odds API，没有电竞专用授权源，没有体育+电竞双源切换、源状态监控、过期提示的完整 UI。源没覆盖的项目，现在只能显示空状态，不能编造——这点原项目本身也是这个原则。
- 没有联赛/国家筛选、日期（今日/明日/选日）、收藏赛事、进行中优先排序、倒计时。

### 首页与视觉
- 只有 odds board，没有任务书的首页结构：顶部体育/电竞/进行中/即将开始/已结束，赛事卡片要联赛名+图标、主客队名+Logo、时间、实时比分、状态、可用赔率、数据更新时间。
- DESIGN.md 是 Instrument Dark（底 #0B0D12，卡片 #14171E），不是 BETBOOM 风格的深黑底+深海军蓝卡片+亮蓝主色+适量紫色+蓝色赔率数字。需要新做一套设计 token，不能直接沿用，也不能复制 BETBOOM / RAYBET 的 Logo、商标和原始代码，只参考布局语言。
- 没有底部导航（比赛/电竞/模拟记录/客服/我的），没有 PWA manifest/添加到主屏幕的完整配置，没有多语言架构。

### 用户与虚拟积分
- 有注册/登录/退出/改密基础和 TOTP，但缺：找回密码、头像、昵称、登录设备记录、安全退出展示。
- 有投注账本，但没有任务书要的独立 virtual_wallets / virtual_ledger / simulated_bets / simulated_settlements / 积分流水页 / 盈亏统计。现有 wagers/ledger 要改造成明确标注“虚拟积分、不可兑换现金”的模拟系统，不能直接当真钱账本用。
- 没有客服工单（customer_tickets）。

### 管理后台
- 只有 market_suspensions + feature_flags + audit_log 这种轻量运营面，没有独立后台、独立登录、五种角色（超级/赛事/数据/客服/财务审计）、权限隔离、管理员 2FA、用户管理、赛事管理、数据管理、虚拟积分调整（带原因/操作人/时间）、客服管理、系统管理（公告、多语言、备份、统计）。
- 不能删财务/积分历史，只能追加和审计，这点要新建表时就定死。

### 数据库对照（任务书第 13 节）
- 已有、可用：users（需扩展头像/昵称/语言）、sports / leagues / events / markets、ledger 相关、audit_log。
- 缺：user_sessions、admin_users / admin_roles / admin_permissions、teams / players、event_scores / event_status、odds_snapshots、data_providers / provider_logs、favorites、virtual_wallets / virtual_ledger、simulated_bets / simulated_settlements、customer_tickets、admin_audit_logs、system_settings。
- 注意命名：现有 wagers/legs/ledger_entries 不要直接改名成 simulated_* 就算完事，要在迁移里明确映射关系和兼容策略。

## 4. 可以直接复用的代码

- ProviderAdapter + synthetic / theoddsapi 两个实现、scheduler 的配额与自适应轮询、normalizer 的指纹去重、change detection。
- Kafka topic 设计：odds.raw.{provider}、odds.normalized（compacted）、price.computed（compacted）、wager.events。
- pricing 的 devig / EV / Kelly / 套利 / steam 检测（改名后可用于模拟信号展示，但要标明是模拟分析，不是投注建议）。
- wsgw 的快照+增量、序列号、重同步、背压；httpapi 的中间件（限流、认证、安全头、超时、trace、requestid）。
- auth 的 argon2id / JWT 轮换 / TOTP / user_limits。
- ledger 的双分录、余额派生视图、settlement 的分级逻辑。
- migrations 00001–00007、compose/Caddy/Helm/Terraform 的部署骨架、DESIGN.md 的无障碍与状态栏思路（视觉 token 要换，思路可留）。
- 测试骨架：odds 数学属性测试、testcontainers 集成、Playwright e2e、Locust。

## 5. 需要重新开发的模块

1. 设计系统：BETBOOM 风格 token（深黑、深海军蓝卡片、亮蓝、紫点缀、浅灰白文字、蓝色赔率、选中蓝边框）、圆角卡片、统一线性图标、手机端优先、RAYBET 式赛事卡片布局。
2. 首页与赛事列表：体育/电竞双 Tab、进行中/即将开始/已结束、今日/明日/日期、联赛/国家筛选、收藏、空状态（无数据不编造）。
3. 体育详情：足球全场/半场/红黄牌/角球/射门（源支持时才显示）；篮球总分/单节/加时。
4. 电竞详情：BO、当前地图、地图比分与全场比分分离、战队 Logo、历史记录（有数据时）。
5. 赛事详情页：顶部信息 + 全场/主要数据/历史记录/比赛详情四个 Tab；每个赔率附来源、更新时间、有效状态，过期显示过期提示。
6. 数据源层：体育源 + 电竞源双适配器、源连接/请求/WebSocket 状态、异常监控、更新时间记录、源无覆盖时明确“暂无数据”。
7. 用户系统补齐：找回密码、头像/昵称、语言设置、登录设备、安全退出、收藏。
8. 虚拟积分系统：初始积分、模拟投注记录/历史、模拟结算、盈亏统计、流水、余额，全部标注虚拟、不可兑换。
9. 独立管理后台：独立域名/路径+独立登录、五角色权限、A–F 六大管理模块、敏感操作二次确认+独立审计、禁删财务/积分历史。
10. 数据库迁移 00008 起：补齐第 13 节缺的表，主键/外键/索引/唯一约束，积分流水追加式不可改。
11. 多语言架构与 PWA：i18n 键、语言切换、manifest、iOS Safari 添加到主屏幕、Android 添加到桌面。
12. 合规与文档：中国大陆 ICP/境内服务器/授权源是法律前置，不是代码能代替的；部署说明、API 文档、管理员/用户手册、测试报告、安全检查报告要随每个阶段交付。

## 6. 预计资源需求

- 开发环境：Docker 是唯一必需的宿主依赖（原项目 prime directive），Go/Node 只用于编辑器，不进构建路径。
- 运行：本地可用 Docker Compose 全栈；生产建议沿用现有思路：香港 VPS + Caddy + Postgres/Timescale + Redis + Kafka，和之前 VALORANT tracker 同一台可复用运维经验，但数据库、 topic、域名要隔离，不能混用。
- 数据源是最大外部依赖：The Odds API 有免费/付费配额，体育覆盖较全，电竞覆盖有限；电竞要另找授权源（需谈授权和费用，未经授权不得抓取/转售/再分发）。没有 Key 时只能跑 synthetic，且必须在 UI 上标明 synthetic，不是真实数据。
- 人力/时间：按任务书 8 个阶段走，每个阶段可运行可验收；不要一次性生成大项目。最重的三块是电竞数据模型+源、独立管理后台、虚拟积分结算与审计。

## 7. 安全风险

- 密钥：ODDS_API_KEY、JWT 签名密钥只放 .env / Secret，绝不进 git、不进前端、不进日志。Compose 已按服务分最小权限传密钥，不要改回整文件 env_file。
- 真钱红线：绝不加充值/提现/兑换/托管、支付通道、KYC 字段。users 表现在就没有这些字段，保持这个状态。
- 假数据风险：synthetic 是随机做市商，不是真实比分/赔率；空状态必须如实显示，过期数据必须标过期，不能当实时用。
- 注入与越权：现有中间件有参数校验、限流、安全头，但新加的管理后台必须做角色权限隔离、管理员 2FA、敏感操作二次确认、审计日志、CSRF、XSS、SQL 注入防护，积分调整只能追加、不能删改历史。
- 依赖与镜像：Go/Node 镜像按 digest 固定，定期扫漏洞；Kafka/Redis/Postgres 不要对外暴露端口，只有 Caddy 对外。
- 中国大陆合规：如将来在大陆提供服务，需合规境内服务器、ICP 备案、授权数据源，不得用代理/跳转规避监管，不得把境外服务器等同于国内许可。这是上线前置，不是部署后补的。

## 8. 下一步（第二阶段）

不推倒 Sharpline，先做：
1. 新建设计 token 与手机端页面骨架（BETBOOM 风格 + RAYBET 卡片布局），保留原有 board/event 逻辑作对照；
2. 补 migrations 00008 的表设计草案，先评审再写代码；
3. 确认电竞数据源选型（授权、覆盖项目、费用、配额），没有授权就不承诺实时电竞数据。

三件事已确认（用户 2026-12-04 10:17）：
- 先审查 Sharpline，再写代码，不直接重开发一套重复系统。
- 不只做漂亮 UI，必须有真正的数据接口、数据库和后台。
- 不假装有实时数据，API 没返回的数据如实显示。
- Openfront 不作为底座，不加真钱充值提现模块。

---

## 补充（2026-12-04 10:18，用户追加）：账户支付资料与资金安全管理

本补充只适用于合法业务的账户资料管理、订阅支付及退款，不得用于真钱博彩充值、下注或提现。

### 支付资料类型（界面预留）
- 支付宝账户
- 银行卡资料
- 其他合法支付服务账户
- 虚拟币地址：仅允许用于合规的非博彩业务场景，不得用于博彩资金收付

### 账户资料管理
添加 / 修改 / 删除支付资料；实名信息核验；账户归属验证；资料变更记录；敏感信息脱敏显示。

### 退款管理
查看合法业务订单；申请退款；退款审核；退款状态；退款记录；退款失败原因；操作日志。
退款必须有订单依据、审核记录和完整审计日志，缺一不可。

### 后台权限（退款相关）
超级管理员 / 财务审核员 / 客服管理员 / 审计管理员。退款审核与最终放行要职责分离，不能一人全程。

### 硬红线（与虚拟积分系统隔离）
- 不得将虚拟积分兑换现金。
- 不得通过支付宝、银行卡或虚拟币变相实现博彩资金结算。
- 支付资料系统与虚拟积分账本物理/逻辑隔离：没有积分→现金的兑换接口，没有充值→投注的资金链路。
- 银行卡等敏感资料不存明文全号，优先走合规支付服务方 token 化；日志不记卡号、密码、密钥；展示一律脱敏。
- 实名核验走有授权的核验渠道，不在库里长期存身份证件影像/号码原文。

### 对 Sharpline 底座的影响
- Sharpline 原库没有支付资料、订单、退款表，也没有 KYC/支付工具字段（00005 明确不做），这部分要全新设计，不能复用投注账本。
- 建议新增表（待 00008 评审）：payment_profiles、payment_profile_changes、legal_orders、refunds、refund_reviews，与 virtual_wallets / virtual_ledger 分开，退款只关联 legal_orders，不关联 simulated_bets。
