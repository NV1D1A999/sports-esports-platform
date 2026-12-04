# 安全检查报告

> 本报告逐项说明后台的安全控制与落实状态。
> 状态只有两种：**已实现**（代码/配置中已落地）或**待验证**
> （需集成冒烟验证后才能确认，未验证不写“通过”）。
> 本项目**没有经过外部渗透测试**，本文不作此宣称；
> 如未来做了外部测试，再在此追加测试机构、日期与结论。

## 检查项

| # | 检查项 | 状态 | 说明 |
| --- | --- | --- | --- |
| 1 | 密码哈希 argon2id | 待验证 | 后端须用 argon2id 存 `password_hash`（`users` / `admin_users`），禁止明文、MD5、SHA1、单轮 SHA256。集成验证时核对：数据库里看不到明文密码；改密后旧哈希失效。 |
| 2 | JWT 短期 + 可吊销 refresh | 待验证 | 访问 JWT 须短期过期；refresh token 须可吊销（吊销后 `user_sessions.revoked_at` / 服务端吊销表生效，旧 token 不可再换新）。验证：吊销后用旧 refresh 换 token 应失败。 |
| 3 | TOTP（管理员二次验证） | 待验证 | `admin_users.totp_secret` / `totp_enabled` 已建表；后端须实现 TOTP 校验，启用后登录必须过 TOTP。`totp_secret` 绝不记入审计与日志。验证：未启用 TOTP 的 super_admin 首次登录后按手册启用并实测。 |
| 4 | RBAC 服务端检查 | 待验证 | 权限矩阵见 `docs/PERMISSIONS.md`；每个管理接口服务端校验权限，无权限返回 403。前端隐藏菜单不是安全边界。验证：逐角色调无权限接口应得 403。 |
| 5 | 参数化 SQL | 待验证 | 所有数据库访问须用参数化查询/ORM 绑定参数，禁止字符串拼接 SQL。验证：代码走查 + 搜索拼接痕迹；登录、搜索框输入 `' OR '1'='1` 不得绕过。 |
| 6 | 审计追加式 | 已实现（表结构）/ 待验证（权限回收） | `admin_audit_logs`、`virtual_ledger` 已在迁移注释中声明追加式，应用层不提供 UPDATE/DELETE；部署时须对应用数据库角色 REVOKE 这两表的 UPDATE、DELETE 权限，仅保留 INSERT/SELECT（REVOKE 语句不在迁移里写，见下文“部署时执行”）。验证：用应用账号尝试 UPDATE/DELETE 应被数据库拒绝。 |
| 7 | 密钥管理 | 已实现（设计）/ 待验证（部署） | 密钥只走环境变量 / 密钥管理服务；`.env.example` 不含真实值；`data_providers.api_key_ref`、`payment_profiles.token_ref` 只存引用名，不存原文；JWT_SECRET 用 `openssl rand -hex 32` 生成。验证：仓库与镜像里搜不到真实密钥；轮换流程可用。 |
| 8 | HTTPS | 已实现（配置）/ 待验证（部署） | Caddy 自动 HTTPS，唯一对外入口；本地 localhost 用内部 CA 会有浏览器警告，属预期。验证：生产域名访问应为可信证书；HTTP 应跳转 HTTPS；HSTS 头已配。 |
| 9 | CORS | 待验证 | `ADMIN_WEB_ORIGIN` 白名单只允许管理前端来源；不允许 `*`；带凭据请求须配合明确来源。验证：非白名单 Origin 调 `/api/*` 应被拒绝。 |
| 10 | 安全头 | 已实现（配置）/ 待验证（部署） | Caddyfile 已配 HSTS、`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、Referrer-Policy、Permissions-Policy。验证：实际响应头逐项核对。 |
| 11 | 限流 | 待验证 | 登录接口须限流（如按 IP + 账号限速、失败多次临时锁定/延迟）；供应商同步、积分调整等写接口也应有限流或幂等保护。验证：短时高频登录应被限流且记入 `admin_login_logs`。 |
| 12 | 日志脱敏 | 已实现（设计）/ 待验证（代码） | 日志与审计不记录密码、TOTP 密钥、API 密钥原文、完整支付账号；登录失败不区分“邮箱错/密码错”。验证：翻查日志样本，确认无上述明文。 |
| 13 | 支付资料隔离与脱敏 | 已实现（表结构） | `payment_profiles` 注释已声明：仅合法订阅/退款用，与虚拟积分隔离；`display_name` 只存脱敏展示值，`token_ref` 只存外部 token 引用；变更记 `payment_profile_changes`。虚拟积分不可兑现、不可提现。验证：建表后核对注释与字段；前台/后台均不展示完整支付账号。 |
| 14 | 备份 | 待验证 | PostgreSQL 须有定期备份（`pgdata` 卷快照或 `pg_dump`）与恢复演练；备份文件须加密存放、与密钥分开保管。验证：做一次备份再恢复到空库，核对表与种子数据完整。 |

## 部署时执行（不在迁移里写危险语句）

应用数据库角色建好后，由部署方在数据库执行（示例，角色名按实际替换）：

```sql
REVOKE UPDATE, DELETE ON admin_audit_logs FROM app_role;
REVOKE UPDATE, DELETE ON virtual_ledger FROM app_role;
-- 仅保留应用所需的 INSERT / SELECT；迁移与种子仍由有 DDL 权限的部署账号执行。
```

> 注意：不要把 REVOKE 写进可重跑的迁移；不要在应用运行账号上留
> DROP / TRUNCATE 等超限权限。

## 未覆盖 / 已知限制

- 未做外部渗透测试；上线前建议至少做一次内部安全走查（按上表逐项打勾）。
- 本报告只覆盖管理后台（admin-api / admin-web / 数据库 / Caddy）；
  前台、供应商侧、支付渠道侧的安全由各自负责人另行评估。
- 发现疑似密钥泄露、审计缺失、越权访问时，立即停用相关账号/密钥并上报，
  不要自行删除日志掩盖。
