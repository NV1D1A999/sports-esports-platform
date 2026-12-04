# 管理后台（admin-web）

BETBOOM 风格体育电竞平台的独立 Web 管理后台。只管理合法赛事信息、数据展示、虚拟积分模拟及系统运营。

**绝不做真钱博彩资金管理、提款审批、充值提现、积分兑现金功能。虚拟积分处处标注“虚拟积分，不可兑换现金”。没有数据就显示空状态，不编造数字。**

## 技术栈

- Next.js 15（App Router）+ React 19 + TypeScript
- Tailwind CSS 3（`tailwind.config.js` + PostCSS，不用 Tailwind v4）
- 无 UI 组件库，手写组件；依赖尽量少

## 本地开发

```bash
cd admin-web
cp .env.example .env.local   # 按需修改 NEXT_PUBLIC_ADMIN_API_URL
npm install
npm run dev                  # http://localhost:3000
```

后端基址取环境变量 `NEXT_PUBLIC_ADMIN_API_URL`，默认 `http://localhost:8080`。
后端在同级 `admin-backend/`，统一返回 JSON `{ ok, data, error }`。

## 构建与生产运行

```bash
npm run typecheck   # npx tsc --noEmit
npm run build       # next build（standalone 输出）
npm run start       # 启动 standalone 产物
```

## Docker

```bash
docker build -t admin-web .
docker run -p 3000:3000 -e NEXT_PUBLIC_ADMIN_API_URL=http://localhost:8080 admin-web
```

多阶段构建（node:20-alpine），`next.config.js` 设 `output: "standalone"`。

## 页面

| 路由 | 内容 |
| --- | --- |
| `/login` | 邮箱 + 密码 + TOTP 6 位登录；失败只显示后端错误，不透露账号是否存在 |
| `/` | 总览：8 张统计卡（总用户数、今日注册、在线用户、体育赛事数、电竞赛事数、数据源状态、异常提醒、服务状态） |
| `/users` | 用户列表 + 手机号/邮箱/用户 ID 搜索 + 详情抽屉（注册时间、登录历史、安全状态、禁用/恢复） |
| `/events` | 体育/电竞筛选、联赛/球队管理、新建赛事、首页展示开关 |
| `/data` | 供应商列表 + 连接测试 + 日志 + 赔率来源与历史 + WS 状态 + 异常告警（过期赔率标“已过期”） |
| `/sim` | 虚拟积分账户、流水、模拟投注、模拟结算；积分调整弹窗必填原因 + 二次确认复选框 |
| `/tickets` | 工单列表 + 详情 + 回复 + 状态流转 |
| `/admins` | 管理员列表 + 创建表单 + 停用 + 分配角色 + 登录记录 |
| `/audit` | 审计日志只读列表（无删除按钮） |
| `/settings` | Logo URL、网站名称、公告、多语言、首页配置、系统日志、备份、运行监控 |
| `/refunds` | 合法订单退款列表 + 审核（仅合法订阅订单退款，与虚拟积分无关） |

## 权限说明

前端按 `/auth/me` 返回的 `permissions` 数组隐藏菜单，**这只是体验优化；服务端已做权限检查，前端隐藏不是安全边界**（见 `src/components/Sidebar.tsx` 注释）。

登录 token 存 `localStorage` 的 `admin_access_token`，refresh token 存 `admin_refresh_token`；401 时自动调 `POST /api/admin/v1/auth/refresh` 换 token，仍失败则跳登录页（见 `src/lib/api.ts`）。

## 目录结构

```
src/
  app/
    layout.tsx            # 根布局 + AuthProvider
    globals.css
    login/page.tsx        # 独立登录页
    (app)/                # 需登录的页面组（共享 Layout：左侧导航）
      layout.tsx
      page.tsx            # 总览
      users/ events/ data/ sim/ tickets/ admins/ audit/ settings/ refunds/
  lib/
    api.ts                # fetch 封装、token 刷新、错误处理
    auth.tsx              # AuthProvider、登录守卫
    useApi.ts             # 列表/单对象加载 hook（loading/error/empty）
  components/
    Layout.tsx Sidebar.tsx StatCard.tsx DataTable.tsx
    EmptyState.tsx Modal.tsx Badge.tsx icons.tsx
```

每个页面都有 loading、error、empty 三种状态；列表为空时显示“暂无数据”，不写死假数据占位。
