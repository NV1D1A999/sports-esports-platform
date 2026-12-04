# 权限矩阵（RBAC）

> 角色与权限的唯一事实来源是数据库种子
> （`migrations/00008_admin.sql` 末尾的 `INSERT`）与本文件。
> 两者不一致时以迁移文件为准，并立即修正本文件。
> 一个管理员可同时拥有多个角色，权限为各角色权限的并集。

## 角色说明

| 角色 | 说明 |
| --- | --- |
| super_admin | 超级管理员：全部权限；账号数量保持最少 |
| event_admin | 赛事管理员：赛事上下线与展示管理 |
| data_admin | 数据管理员：供应商与数据接入管理 |
| support_admin | 客服管理员：用户查看与工单处理 |
| finance_auditor | 财务审计：合法订单退款审核与审计查看 |

## 完整矩阵（5 角色 × 18 权限）

`✓` = 有权限；空白 = 无权限。

| 权限 | super_admin | event_admin | data_admin | support_admin | finance_auditor |
| --- | :---: | :---: | :---: | :---: | :---: |
| dashboard.view | ✓ | ✓ | ✓ | ✓ | ✓ |
| users.view | ✓ |  |  | ✓ | ✓ |
| users.manage | ✓ |  |  |  |  |
| events.view | ✓ | ✓ | ✓ |  |  |
| events.manage | ✓ | ✓ |  |  |  |
| data.view | ✓ | ✓ | ✓ |  | ✓ |
| data.manage | ✓ |  | ✓ |  |  |
| sim.view | ✓ |  |  |  | ✓ |
| sim.adjust | ✓ |  |  |  |  |
| tickets.view | ✓ |  |  | ✓ |  |
| tickets.manage | ✓ |  |  | ✓ |  |
| admins.view | ✓ |  |  |  |  |
| admins.manage | ✓ |  |  |  |  |
| settings.view | ✓ |  |  |  |  |
| settings.manage | ✓ |  |  |  |  |
| audit.view | ✓ |  |  |  | ✓ |
| refunds.view | ✓ |  |  | ✓ | ✓ |
| refunds.review | ✓ |  |  |  | ✓ |
| **合计** | **18** | **4** | **4** | **5** | **7** |

## 强制规则

### 1. 服务端每接口检查，前端隐藏不是安全边界

- 每一个管理接口都必须在服务端校验调用者是否拥有对应权限
  （查 `admin_user_roles` → `admin_role_permissions`），无权限返回 403。
- 前端按权限隐藏菜单/按钮只是为了体验，不做安全假设：直接调接口、
  改前端代码、伪造请求都绕不过服务端检查。
- 集成验证必须覆盖“无权限角色直接调接口应得 403”的用例
  （见 `docs/TEST-REPORT.md`）。

### 2. 职责分离（Separation of Duties）

| 分离项 | 规则 | 依据 |
| --- | --- | --- |
| 退款审核不能由客服执行 | support_admin 只有 `refunds.view`，没有 `refunds.review`；退款批准/驳回只能由 finance_auditor（及 super_admin）执行 | 客服既接诉求又批钱，存在自批自利风险 |
| 积分调整不能由财务审计执行 | finance_auditor 只有 `sim.view`，没有 `sim.adjust`；调积分只能由 super_admin 执行 | 审计者不能同时是被审计操作的执行者；调积分须留原因并记审计，审计角色只读核查 |
| 用户管理与工单处理分离 | `users.manage`（禁用/恢复用户）只有 super_admin；support_admin 只有 `users.view` + 工单处理权 | 客服不能单方面封禁用户 |
| 管理员管理只归超级管理员 | `admins.view` / `admins.manage` 只有 super_admin | 角色分配权不下放，防止权限自我放大 |
| 系统设置只归超级管理员 | `settings.view` / `settings.manage` 只有 super_admin | 设置影响全局展示与模拟流程 |

### 3. 变更流程

- 新增权限/调整映射：改迁移种子的映射 `INSERT`（新部署）并同步更新
  本文件矩阵与 `docs/TEST-REPORT.md` 的用例；已部署环境用带审计的
  管理操作或后续迁移调整，不要直接改库且不留痕。
- 给人授权：只在“管理员”模块分配已有角色，不要为某人单独造
  “特批权限”；临时授权要写明到期回收时间并按期回收。
- 权限回收：调岗/离职当天回收角色或禁用账号（见 `docs/ADMIN-MANUAL.md`
  第 8 节）。
