# 体育电竞平台 — 独立 Web 管理后台

BETBOOM 风格体育电竞平台的独立 Web 管理后台，只管理合法赛事信息、
数据展示、虚拟积分模拟及系统运营。

## 红线声明

- **无真钱**：绝不做真钱博彩资金管理、提款审批、充值提现、积分兑现金、
  规避监管功能。
- **虚拟积分与支付隔离**：虚拟积分仅用于模拟展示，不可兑现、不可提现、
  不与任何支付 / 现金系统挂钩；支付资料（`payment_profiles`）仅用于
  合法订阅 / 退款，且只存脱敏展示值与外部 token 引用。
- **Openfront 未采用**：本项目不采用 Openfront。
- **Sharpline 未复制代码**：Sharpline 仅作为审查报告的参考思路，
  本项目未复制其任何代码。

## 模块清单

| 模块 | 说明 | 权限要点 |
| --- | --- | --- |
| 首页 | 总览卡片（赛事、工单、退款、供应商状态） | `dashboard.view` |
| 用户 | 用户查看、禁用/恢复 | `users.view` / `users.manage`（仅 super_admin） |
| 赛事 | 赛事、比分、盘口/赔率快照展示 | `events.view` / `events.manage` |
| 数据 | 数据供应商、拉取日志、手动同步 | `data.view` / `data.manage` |
| 模拟积分 | 虚拟钱包、流水、模拟投注与结算 | `sim.view` / `sim.adjust`（仅 super_admin） |
| 客服 | 工单查看、回复、改状态 | `tickets.view` / `tickets.manage` |
| 管理员 | 管理员账号与角色分配 | `admins.view` / `admins.manage`（仅 super_admin） |
| 审计 | 追加式审计日志查看 | `audit.view` |
| 系统设置 | 系统键值设置 | `settings.view` / `settings.manage`（仅 super_admin） |
| 退款 | 仅合法订单退款审核 | `refunds.view` / `refunds.review`（客服不能审核） |

完整权限矩阵见 `docs/PERMISSIONS.md`；操作步骤见 `docs/ADMIN-MANUAL.md`；
安全检查见 `docs/SECURITY-AUDIT.md`；测试骨架见 `docs/TEST-REPORT.md`。

## 目录结构

```text
sports-esports-platform/
├── README.md                    # 本文件
├── .env.example                 # 环境变量示例（只含占位值，无真实密钥）
├── admin-backend/               # Go 后端（net/http + pgx + argon2id + JWT + TOTP）
├── admin-web/                   # Next.js 15 前端（TypeScript + Tailwind）
├── migrations/
│   └── 00008_admin.sql          # PostgreSQL 17 迁移（31 张表 + 种子角色/权限）
├── deploy/
│   ├── compose.yaml             # postgres + redis + admin-api + admin-web + caddy
│   └── Caddyfile                # 唯一对外入口，自动 HTTPS
└── docs/
    ├── ADMIN-MANUAL.md          # 后台操作手册
    ├── PERMISSIONS.md           # 权限矩阵（5 角色 × 18 权限）
    ├── SECURITY-AUDIT.md        # 安全检查报告
    └── TEST-REPORT.md           # 测试报告（构建冒烟通过，联调待复测）
```

## 冒烟验证（2026-12-04）

- Go：`go vet` 通过、`go build` 通过；无 JWT_SECRET / 数据库不可达时按预期启动失败。
- 前端：`tsc --noEmit` 通过、`npm run build` 通过（14 页，11 条业务路由）；`GET /login` 返回 200。
- 未验证：本机无 Docker/Postgres/Redis，`docker compose up`、迁移执行、登录/TOTP/RBAC 联调均未验证，见 `docs/TEST-REPORT.md` 的 S10–S12 / D1。

## 一键启动

前置：已安装 Docker 与 Docker Compose 插件；`admin-backend` /
`admin-web` 源码已在本目录下。

```bash
# 1. 在项目根目录复制并填写环境变量（不要提交填好真实密钥的 .env）
cp .env.example .env
#    JWT_SECRET 用 openssl rand -hex 32 生成；
#    ADMIN_INIT_PASSWORD 设一个强口令，首次登录后立即改掉。

# 2. 启动（-f 指定 deploy 下的 compose 文件，--env-file 指定根目录的 .env）
docker compose -f deploy/compose.yaml --env-file .env up -d --build

# 3. 执行数据库迁移（首次部署；按实际连接串替换）
#    示例：psql "$DATABASE_URL" -f migrations/00008_admin.sql

# 4. 打开后台
#    https://localhost
#    或 https://<ADMIN_HOST>
```

停止：`docker compose -f deploy/compose.yaml --env-file .env down`
（不加 `-v` 时保留 `pgdata` 数据卷；删卷会丢全部数据，谨慎操作）。

## 后台网址

- 本地：`https://localhost`
- 生产：`https://<ADMIN_HOST>`（`ADMIN_HOST` 在 `.env` 中设置，
  如 `admin.example.com`）
- 只有 Caddy 对外暴露 80/443；admin-api（8080）与 admin-web（3000）
  只在 Docker 内网互访，不直接对外暴露。
- 本地用 `localhost` 时 Caddy 使用内部 CA，浏览器会报证书警告，
  属预期行为（点“高级 → 继续前往”）；生产用真实域名时 Caddy
  自动签发可信证书，不应出现警告。

## 超级管理员初始化

1. 首次启动前，在 `.env` 中设置 `ADMIN_INIT_EMAIL` 与
   `ADMIN_INIT_PASSWORD`。
2. `admin-api` 首次启动时按此创建唯一的 `super_admin` 账号；
   同邮箱管理员已存在时不再重复创建。
3. **首次登录后立即做两件事**：改一个强口令，并启用 TOTP。
4. 之后的新管理员在后台“管理员”模块创建，不在 SQL 里手写账号；
   种子数据中没有任何管理员账号，也没有任何赛事 / 赔率假数据。
5. `ADMIN_INIT_PASSWORD` 只是初始口令，不要长期使用、不要多人共用。

## 常用文档

- 操作手册：`docs/ADMIN-MANUAL.md`
- 权限矩阵：`docs/PERMISSIONS.md`
- 安全检查报告：`docs/SECURITY-AUDIT.md`
- 测试报告骨架：`docs/TEST-REPORT.md`（结果列为“待冒烟验证”，
  不要伪造通过，留给集成验证后填写）
