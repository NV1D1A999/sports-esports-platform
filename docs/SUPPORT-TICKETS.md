# 客服工单（2026-12-04 做真）

> 工单从本地演示改为真实创建：用户在 user-web `/support` 提交后写入
> 数据库 `customer_tickets`，管理员在 admin-web 工单页回复/改状态，
> 用户在“我的工单”里看到回复与状态变化。本文件只讲工单，不改
> `docs/TEST-REPORT.md` 的既有结论。

## 字段

`customer_tickets`（迁移 `00011_support_tickets.sql`，只做加法）：

| 字段 | 说明 |
| --- | --- |
| `id` | 工单 ID（UUID） |
| `user_id` | 创建用户 ID（必填，取自用户 JWT，不取客户端传值） |
| `title` | 标题（必填，最多 100 字） |
| `body` | 内容（必填，最多 2000 字；接口接受 `content` 或 `body` 任一键） |
| `contact` | 联系方式（可选，最多 100 字，如邮箱/电话/QQ） |
| `category` | `feedback` / `complaint` / `other`（默认 `feedback`） |
| `status` | `open` / `in_progress` / `resolved` / `closed` |
| `created_at` / `updated_at` | 创建/更新时间 |

状态中文标签（前后端同一映射）：`open`=待处理、`in_progress`=处理中、
`resolved`=已回复、`closed`=已关闭。

`ticket_replies`：每条回复记 `ticket_id`、`author_kind`（`admin`/`user`）、
`admin_id`（管理员回复时）或 `user_id`（用户回复时）、`content`、`created_at`。

## 鉴权规则（全程一致）

1. **用户侧只认用户 JWT**（`kind=user`，与管理员 JWT 隔离）：
   `POST /api/v1/me/tickets`、`GET /api/v1/me/tickets`、
   `GET /api/v1/me/tickets/{id}`。管理员 token 调用户接口一律 401，
   用户 token 调 `/api/admin/v1` 一律 401。
2. **未登录创建一律 401，没有游客流程**：无 token 或 token 无效时，
   `UserAuth` 中间件直接返回 401，前端 `/support` 未登录时禁用提交
   并提示去“我的”页登录。不要混用游客创建。
3. **用户只能看到自己的工单**：列表强制 `WHERE user_id=本人`；
   详情按 `id + user_id` 查询，别人的工单返回 404（不泄露存在性）。
4. **管理员侧走现有 RBAC**（`/api/admin/v1/tickets`）：
   列表/详情需 `tickets.view`；回复/改状态需 `tickets.manage`。
   `tickets.manage` 只有 `support_admin` 与 `super_admin` 持有，
   `event_admin` / `data_admin` / `finance_auditor` 调回复或改状态
   一律 403（前端隐藏不是安全边界，后端每次都校验）。
5. **回复与改状态留操作记录**：回复写入 `ticket_replies`，并记一条
   `admin_audit_logs`（`tickets.reply`，含操作人 `admin_id` 与改后
   状态）；改状态记 `tickets.status`。审计表是 append-only，不可改。

## 状态流转

- 创建时 `open`（待处理）。
- 管理员回复时，若工单还是 `open`，自动转 `in_progress`（处理中）；
  已是处理中/已回复/已关闭的不动。
- 用户追加回复时，若工单是 `resolved`（已回复），自动回到
  `in_progress`（用户对答复不满意或有补充）；`open` / `in_progress`
  不动。已关闭（`closed`）的工单不接受追加回复（400
  `ticket_closed`），如需继续沟通请新建工单或请管理员重开。
- 管理员可在工单页把状态改为任意合法值（待处理/处理中/已回复/已关闭）；
  通常回复后由管理员手动改为“已回复”，问题彻底结束改为“已关闭”。

## 接口一览

| 方法与路径 | 鉴权 | 说明 |
| --- | --- | --- |
| `POST /api/v1/me/tickets` | 用户 JWT | 创建工单，201 返回工单（含 `status_label`） |
| `GET /api/v1/me/tickets` | 用户 JWT | 我的工单列表（可按 `status` 筛选，英文或中文均可） |
| `GET /api/v1/me/tickets/{id}` | 用户 JWT | 我的工单详情（含 `replies`） |
| `POST /api/v1/me/tickets/{id}/replies` | 用户 JWT | 用户追加回复，201；只能给自己的工单追加（他人 404，未登录 401，已关闭 400 `ticket_closed`）；`resolved` 的工单被追问后回到 `in_progress` |
| `GET /api/admin/v1/tickets` | `tickets.view` | 管理员列表（可按 `status` 筛选） |
| `GET /api/admin/v1/tickets/{id}` | `tickets.view` | 管理员详情（含 `replies`） |
| `POST /api/admin/v1/tickets/{id}/reply` | `tickets.manage` | 管理员回复（`body` 或 `content`），201 |
| `PATCH /api/admin/v1/tickets/{id}/status` | `tickets.manage` | 改状态（英文或中文标签），200 |

## 验证

逐项 curl 实测记录见 `/tmp/tickets-test.md`（注册→创建→库计数→
未登录 401→管理员回复→用户端看到回复/状态变化→他人看不到→
无权限角色 403，以及 410 手工录入回归）。

用户追加回复（2026-12-05）：脚本 `/tmp/reply-e2e.sh`，日志
`/tmp/reply-e2e.log`，20/20 通过（未登录 401、他人 404、空内容
400、本人追加 201、resolved 追问后回到 in_progress、管理员详情
含用户回复、已关闭追加 400 `ticket_closed`、手工录入回归 410）。
用户端 `/support` 详情区有追加回复框（已关闭时只显示提示），
文案走 i18n（zh/en 各 6 键）。浏览器点击流程未验（只有 curl +
构建验证）。
