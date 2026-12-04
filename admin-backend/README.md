# admin-backend — 独立 Web 管理后台（Go）

BETBOOM 风格体育电竞平台的独立管理后台后端。只管理**合法赛事信息、数据展示、
虚拟积分模拟及系统运营**。绝不做真钱博彩资金管理、提款审批、充值提现、积分兑现
金、规避监管功能。虚拟积分与任何支付/现金系统隔离。没有数据就返回空列表，不编造。

技术栈：Go 1.23，标准库 `net/http` mux（无 Gin/Echo），PostgreSQL（pgx/v5），
Redis（go-redis/v9）。

## 快速开始

### 本地运行

```bash
cd admin-backend
export DATABASE_URL=postgres://user:pass@localhost:5432/platform?sslmode=disable
export REDIS_ADDR=localhost:6379          # 可选；未配置时登录锁定与在线统计降级
export JWT_SECRET='<强随机密钥>'            # 必填，缺失则启动失败
export ADMIN_WEB_ORIGIN=https://admin.example.com
export ADMIN_INIT_EMAIL=admin@example.com  # 仅首次启动且 admin_users 为空时创建
export ADMIN_INIT_PASSWORD='<至少 8 位>'    # 密码绝不打印到日志
export PORT=8080
go run .
```

> 本机没有预装 Go 时：从 https://go.dev/dl/ 下载 go1.23.x 解压后把 `bin` 加入 PATH。

### Docker 构建

```bash
docker build -t admin-backend .
docker run --rm -p 8080:8080 \
  -e DATABASE_URL='postgres://...' \
  -e REDIS_ADDR='redis:6379' \
  -e JWT_SECRET='<强随机密钥>' \
  -e ADMIN_WEB_ORIGIN='https://admin.example.com' \
  admin-backend
```

多阶段构建：`golang:1.23-alpine` 构建，`gcr.io/distroless/static:nonroot` 运行。
注意：distroless 镜像内**没有 `pg_dump`**，因此 `POST /settings/backup` 会如实
返回 501（不假装成功）；需要备份功能时请使用含 `pg_dump` 的镜像或外部备份。

## 环境变量

| 变量 | 必填 | 说明 |
| --- | --- | --- |
| `DATABASE_URL` | 是 | PostgreSQL 连接串 |
| `JWT_SECRET` | 是 | JWT 签名密钥，缺失启动失败，不进日志 |
| `REDIS_ADDR` | 否 | 如 `localhost:6379`；缺失则降级（无登录锁定计数、无 Redis 在线键） |
| `ADMIN_WEB_ORIGIN` | 否 | 唯一允许跨域的管理前端 Origin；未配置则不放行任何跨域 |
| `USER_WEB_ORIGIN` | 否 | 用户端来源（逗号分隔），公开接口 `/api/v1` 的 CORS 白名单；本地开发如 `http://127.0.0.1:3001` |
| `ADMIN_INIT_EMAIL` / `ADMIN_INIT_PASSWORD` | 否 | 仅首次启动且 `admin_users` 为空时创建超级管理员；日志只打印 `已创建初始超级管理员 <email>，请立即登录后修改密码`，绝不打印密码 |
| `PORT` | 否 | 默认 8080 |
| `MIGRATIONS_DIR` | 否 | 默认 `../migrations`（即平台仓库 `migrations/*.sql`） |
| `BACKUP_DIR` | 否 | 默认 `./backups` |

## 启动行为

1. 连接 PostgreSQL；失败则退出。
2. 执行 `MIGRATIONS_DIR/*.sql` 中尚未执行的迁移，用 `schema_migrations`
   表记录版本（幂等）。**注意：本仓库交付时平台 `migrations/` 目录尚未就位，
   目录缺失时只记一条警告并继续启动，不会因此退出；迁移就位后重启即会执行。**
3. 按上表规则创建初始超级管理员（若已存在则不创建）。
4. 监听 `:PORT`。

## API

全部挂在 `/api/admin/v1` 前缀下（除 `/healthz`、`/readyz`）。统一返回：

```json
{ "ok": true, "data": {...}, "error": null }
{ "ok": false, "data": null, "error": { "code": "...", "message": "..." } }
```

分页：`{ "items": [...], "total": N, "page": 1, "page_size": 20 }`。

认证：`Authorization: Bearer <access_token>`，access 15 分钟，refresh 7 天
（存 `admin_sessions` 表，可吊销；refresh 会轮换，旧 token 作废）。

| 方法与路径 | 权限 | 说明 |
| --- | --- | --- |
| POST `/auth/login` | — | `{email,password,totp_code?}`；TOTP 未启用直接发 token，已启用必须传 6 位；失败一律 401，不透露账号是否存在；成功记 `admin_login_logs`；连续 5 次失败锁定 15 分钟（Redis 计数） |
| POST `/auth/refresh` | — | `{refresh_token}`，轮换 refresh |
| POST `/auth/logout` | 登录 | 吊销 refresh 会话 |
| GET `/auth/me` | 登录 | 当前管理员 |
| POST `/auth/totp/setup` | 登录 | 返回 otpauth URL + secret（只返回一次，未启用状态保存） |
| POST `/auth/totp/verify` | 登录 | `{code}`，校验通过后启用 |
| POST `/auth/change-password` | 登录 | 校验原密码，新密码 ≥8 位，成功后吊销全部 refresh 会话 |
| GET `/dashboard/overview` | dashboard.view | 总用户、今日注册、在线用户（Redis 在线键或近 15 分钟活跃 session）、体育/电竞赛事数、供应商状态、近 24h 异常告警数、db/redis 状态；全是真实 COUNT，无数据为 0/空 |
| GET `/users?q=&phone=&email=&id=` | users.view | 模糊搜昵称/邮箱/手机号 |
| GET `/users/{id}` | users.view | 含虚拟积分余额（若钱包表存在） |
| GET `/users/{id}/sessions` | users.view | |
| POST `/users/{id}/disable`、`/enable` | users.manage | 写审计 |
| GET `/sports`、POST `/sports` | events.view / manage | Phase 3 新增：运动（建联赛前置） |
| GET `/events?type=&status=&league_id=` | events.view | |
| POST `/events` | events.manage | |
| PATCH `/events/{id}` | events.manage | |
| PATCH `/events/{id}/score` | events.manage | Phase 3 新增：比分 upsert（半场/红黄牌/角球/地图分只传有源的字段） |
| POST `/events/{id}/visibility` | events.manage | `{featured,hidden}` |
| GET `/leagues`、POST `/leagues` | events.view / manage | |
| GET `/teams`、POST `/teams` | events.view / manage | |
| GET `/providers`、POST `/providers` | data.view / manage | |
| POST `/providers/{id}/test` | data.manage | 真实 HEAD（失败时 GET）到 `base_url`，超时 5s，记 `provider_logs`，返回 `reachable`/`latency_ms`，不伪造比分 |
| GET `/providers/{id}/logs` | data.view | |
| GET `/odds?event_id=` | data.view | `odds_snapshots`；`observed_at` 超 10 分钟即 `is_stale: true` |
| POST `/odds` | data.manage | Phase 3 新增：赔率快照 `{market_id,selection,decimal_odds,provider_id?,observed_at?}` |
| POST `/markets` | data.manage | Phase 3 新增：盘口 `{event_id,name,market_type}` |
| GET `/ws-status` | data.view | 无 WS 服务时如实返回 `status: "not_connected"`、订阅计数 0、Redis 状态 |
| GET `/data/alerts` | data.view | |
| GET `/sim/wallets`、`/sim/ledger?user_id=`、`/sim/bets`、`/sim/settlements` | sim.view | 虚拟积分只读 |
| POST `/sim/adjust` | sim.adjust | `{user_id,delta_points,reason,confirm}`；reason 必填、confirm 必须 true，否则 400；同一事务内写 `virtual_ledger` 追加行 + 更新 `virtual_wallets` + 写审计；余额不允许变负 |
| POST `/sim/bets/{id}/settle` | sim.adjust | Phase 5 新增：模拟投注结算 `{result: won\|lost\|void}`；won 返 `round(stake×odds)`，void 退本金；重复结算 409 |
| GET `/tickets`、GET `/tickets/{id}` | tickets.view | 详情含回复列表 |
| POST `/tickets/{id}/reply`、PATCH `/tickets/{id}/status` | tickets.manage | |
| GET `/admins`、POST `/admins` | admins.view / manage | 创建时密码 ≥8 位，Argon2id 存储 |
| PATCH `/admins/{id}/disable` | admins.manage | `{disabled}`，禁用后立即吊销其会话；不能禁用自己 |
| POST `/admins/{id}/roles` | admins.manage | `{role}` |
| GET `/admins/{id}/logins` | admins.view | |
| GET `/audit-logs` | audit.view | 只读；**全代码库无 `admin_audit_logs` 的 DELETE/UPDATE 接口** |
| GET `/settings`、PATCH `/settings` | settings.view / manage | 键值配置 upsert |
| GET `/settings/logs` | settings.view | settings 相关审计 |
| POST `/settings/backup` | settings.manage | 有 `pg_dump` 则执行并返回文件名；无则 501 并写明原因 |
| GET `/payment-profiles?user_id=` | refunds.view | 脱敏：卡号只留后 4 位（查询时就不取全卡号），持卡人姓名只留首字 |
| GET `/legal-orders` | refunds.view | |
| GET `/refunds` | refunds.view | 退款只关联 `legal_orders`，绝不关联 `simulated_bets` |
| POST `/refunds/{id}/review` | refunds.review | `{decision: approved\|rejected, note}`，仅 pending 可审 |
| GET `/healthz`、GET `/readyz` | — | 存活 / 就绪（DB、Redis 若配置） |

### 公开接口 `/api/v1`（Phase 3/4/5，用户端用；无管理员 JWT）

只读赛事/赔率 + 用户账户 + 虚拟积分模拟；与 `/api/admin/v1` 完全分开。
公开读接口 Redis 缓存 30 秒（`X-Cache: MISS/HIT`），管理员写操作即时失效；
认证写接口另有每 IP 30/min 限流；登录失败按邮箱 5 次锁定 15 分钟。
用户 JWT 与管理员 JWT 互不通用（用户 token 含 `kind=user`）。

| 方法与路径 | 认证 | 说明 |
| --- | --- | --- |
| GET `/events?kind=&status=&date=&league=&q=&sport=&region=` | 无 | `status`：live\|upcoming\|ended；隐藏赛事不返回；无比分行时不返回 score 键、不填 0 |
| GET `/events/{id}` | 无 | 详情：比分/主要数据（`stats`，缺失字段不返回）/历史交锋/比赛详情 + 最新赔率 |
| GET `/events/{id}/odds` | 无 | 最新快照（每盘口每选项一条），附来源、`observed_at`、`is_stale`（超 10 分钟） |
| GET `/leagues?kind=` | 无 | 空表返回空列表 |
| GET `/providers/status` | 无 | 供应商状态 + 最后更新时间；未配置时 `status: "not_configured"` |
| GET `/ws-status` | 无 | 如实返回 `not_connected`（本后端无 WS 服务）；实时更新走用户端 30 秒轮询 |
| POST `/auth/register` | 无 | 注册即开虚拟钱包，初始虚拟积分 1000（`sim.initial_grant_points`） |
| POST `/auth/login`、`/auth/refresh` | 无 | 用户登录/换 token；失败一律 401，不透露账号是否存在 |
| POST `/auth/forgot-password` | 无 | 恒 200；token 只存 SHA-256 摘要，1 小时有效；**邮件通道未配置时 `mail_sent:false`，不假装已发邮件** |
| POST `/auth/reset-password` | 无 | `{token,new_password}`；用后作废 |
| POST `/auth/logout`、`/auth/change-password` | 用户 JWT | 退出拉黑 access token 并吊销 refresh 会话 |
| GET `/me`、PATCH `/me` | 用户 JWT | 资料：昵称/头像/语言 |
| GET `/me/devices`、`/me/favorites`，POST `/me/favorites`，DELETE `/me/favorites/{event_id}` | 用户 JWT | 登录设备记录；收藏赛事 |
| GET `/sim/wallet`、`/sim/ledger`、`/sim/bets`、`/sim/stats` | 用户 JWT | 虚拟积分钱包/流水/投注/盈亏统计（虚拟积分，不可兑换现金） |
| POST `/sim/bets` | 用户 JWT | 模拟投注 `{market_id,selection,stake_points}`；赔率取后端最新快照，过期/无赔率/余额不足/赛事已关均 400 |

## RBAC

每接口都在服务端查 `admin_role_permissions`（`internal/middleware`），绝不只靠
前端。`super_admin` 拥有全部权限；角色权限种子与迁移一致：

- `event_admin`: dashboard.view, users.view, events.view, events.manage
- `data_admin`: dashboard.view, data.view, data.manage
- `support_admin`: dashboard.view, users.view, tickets.view, tickets.manage
- `finance_auditor`: dashboard.view, sim.view, refunds.view, refunds.review, audit.view（无 sim.adjust）

若 `admin_role_permissions` 表暂不可读，代码以同名的内置角色权限表兜底。

## 安全要点

- 全部 SQL 参数化查询；密码 Argon2id（m=64MiB, t=1, p=4）；JWT secret 不进日志；
  请求日志只记方法/路径/状态/耗时，不记请求体、密码与密钥。
- CORS 只允许 `ADMIN_WEB_ORIGIN`；安全头（nosniff / DENY 帧 / CSP `default-src 'none'`）。
- 全局限流：内存令牌桶 120 请求/分钟/IP；登录另有 Redis 5 次失败锁定 15 分钟。
- 支付资料返回时脱敏；`admin_audit_logs` 只 INSERT。

## 假定的表结构（与迁移对齐用）

代码按以下表/列名编写；若平台迁移用了不同列名，请以迁移为准调整本后端
（或调整迁移），不要在两侧各留一套：

`admin_users(id, email, password_hash, role, totp_secret, totp_enabled, disabled, created_at, updated_at)`、
`admin_role_permissions(role, permission)`、`admin_sessions(id, admin_id, refresh_token_hash, expires_at, revoked_at, ip_address, user_agent)`、
`admin_login_logs(admin_id, email, success, ip_address, user_agent)`、
`admin_audit_logs(admin_id, action, resource_type, resource_id, details jsonb, ip_address)`、
`users(id, nickname, email, phone, disabled, created_at)`、
`user_sessions(id, user_id, ip_address, user_agent, created_at, last_seen_at, expires_at)`、
`events(id, title, type, status, league_id, home_team_id, away_team_id, starts_at, featured, hidden, created_at, updated_at)`、
`leagues(id, name, type, country)`、`teams(id, name, league_id)`、
`providers(id, name, base_url, status)`、`provider_logs(provider_id, reachable, latency_ms, status_code, error, checked_at)`、
`odds_snapshots(id, event_id, provider, odds jsonb, observed_at)`、`data_alerts(id, severity, message, provider_id, resolved, created_at)`、
`virtual_wallets(user_id PK, balance_points)`、`virtual_ledger(id, user_id, delta_points, balance_after, reason, admin_id)`、
`simulated_bets(id, user_id, event_id, points, status)`、`sim_settlements(id, bet_id, user_id, points, result)`、
`tickets(id, user_id, subject, body, status)`、`ticket_replies(id, ticket_id, admin_id, body)`、
`settings(key PK, value jsonb)`、`payment_profiles(id, user_id, holder_name, card_brand, card_last4, status)`、
`legal_orders(id, user_id, amount, currency, status, description)`、
`refunds(id, legal_order_id, user_id, amount, status, decision_note, reviewed_by)`。
另有启动时自动创建的 `schema_migrations(version, applied_at)`。

读接口在表缺失时返回空列表/0 而不是编造数据；写接口在表缺失时返回 500。

## 冒烟结果（2026-12-04，Go 1.23.0 本地安装）

- `go vet ./...`：通过（exit 0）。
- `go build -o /tmp/admin-backend-test .`：通过（exit 0），生成约 16MB 二进制。
- 启动冒烟：无环境变量时打印 `配置错误: JWT_SECRET is required` 并退出；
  仅给 `JWT_SECRET` + 不可达 `DATABASE_URL` 时打印数据库连接失败并退出。
  未做真实 DB/Redis 联调（本机无数据库），需在有 Postgres 的环境验证登录与各接口。
- `go mod tidy` 注意事项：pgx v5.7.5 要求 x/crypto v0.37（需 Go 1.24+），
  故锁定 pgx v5.7.2 + x/crypto v0.31.0 以保持 `go 1.23`；升级 Go 前不要升级 pgx。
