# 免费部署指南（Render 全家桶：前端 + 后端 + Postgres）

> 状态：代码已推到 GitHub 仓库 `NV1D1A999/sports-esports-platform`（公开）。
> 香港阿里云 VPS 只给 VALORANT 战绩 App 用，本平台不部署在那里。
> 本指南不买任何付费服务、不接真实赔率源、手工录入赔率保持关闭（410）。
>
> 2026-12-05 更新：Vercel 路线已放弃——Vercel 注册要收中国大陆手机号验证码，
> 用户收不到。前端改走 Render 免费 Node 服务，与后端、数据库同在 Render，
> 一家包办，不用 Vercel。

## 架构

| 部分 | 平台 | 免费档 |
| --- | --- | --- |
| 用户端 user-web（手机打开的页面，Next.js 15 standalone） | Render 免费 Web Service（Node） | 免费 |
| 后端 admin-backend（Go，含公开 `/api/v1` 与管理 `/api/admin/v1`） | Render 免费 Web Service（Go） | 免费 |
| 数据库 Postgres | Render 免费 Postgres（30 天无活动删除）或 Neon 免费档（推荐，用户已有 Neon 账号） | 免费 |

管理后台 admin-web 本次不部署，留在本地；VPS 上的管理操作以后再说。

## 一、部署到 Render（按 render.yaml 一次建好两个服务 + 数据库）

1. 打开 Render 仪表板，用已有的 Render 账号登录（战绩 App 后端 1.2.12 已在 Render 上，就是同一个账号）。

2. New → Blueprint → 选仓库 `NV1D1A999/sports-esports-platform`。

   如果仓库是新建的，先在 Render 里点 GitHub 连接授权（只授权这一个仓库）。

3. Render 检测到仓库根目录的 `render.yaml`（Blueprint）后，按提示创建：
   - 服务名 `sports-esports-backend`，环境 Go，免费档（Free）。
   - 服务名 `sports-esports-user-web`，环境 Node，免费档（Free）。
   - 数据库 `sports-esports-db`，免费档（Free）。
   - `JWT_SECRET` 与 `ADMIN_INIT_PASSWORD` 由 Render 自动生成（`generateValue`），
     生成后去 Environment 页面复制保存好——初始管理员密码只在部署日志里出现一次，
     部署完请立即登录管理后台改掉（管理后台本次未部署，改密等 admin-web 上线后再做；
     也可以先用 `curl` 调管理接口改）。
   - `ADMIN_INIT_EMAIL` 默认 `admin@example.com`，可改成自己的邮箱。

4. 数据库二选一（只能选一个填 `DATABASE_URL`）：
   - **A. Render 免费 Postgres**：Blueprint 已自动把连接串填进 `DATABASE_URL`，
     什么都不用做。限制：创建 30 天后会被 Render 删除（+14 天宽限），数据会丢——只适合预览。
   - **B. Neon 免费档（推荐）**：用已有的 Neon 账号（项目 `valorant-pro-tracker`，
     新加坡区）新建一个数据库（例如 `sports_esports`），把连接串（带 `sslmode=require`）
     粘贴到 Render 后端服务的 `DATABASE_URL` 环境变量，覆盖 Blueprint 的值。
     Neon 免费：每月 100 CU-hours、1 GB 存储、闲置 5 分钟缩零（首次查询慢几秒），
     无自动备份（重要数据请定期 `pg_dump` 人工备份）。

5. 等两个服务都构建完成。后端启动时自动应用迁移 00008–00011（`MIGRATIONS_DIR=./migrations`，
   迁移文件在仓库 `admin-backend/migrations/`），建好所有表并创建初始超级管理员。

6. 记下两个地址，例如：
   - 后端：`https://sports-esports-backend.onrender.com`
   - 前端：`https://sports-esports-user-web.onrender.com`

   打开 `https://<后端地址>/healthz` 应返回 ok；
   打开 `https://<后端地址>/api/v1/providers/status` 应返回
   `status: not_configured`（无数据源，如实显示）。

## 二、核对前端的后端地址（必须做，否则前端调不到接口）

前端构建时把 `NEXT_PUBLIC_USER_API_BASE` 写进了页面。Blueprint 里填的是占位值
`https://sports-esports-backend.onrender.com`（按默认服务名推断）。

1. 去 Render 仪表板核对后端服务的真实地址。
2. 如果真实地址和占位值不一致：去前端服务 `sports-esports-user-web` 的
   Environment 页面，把 `NEXT_PUBLIC_USER_API_BASE` 改成真实地址（末尾不要加斜杠），
   再点 Manual Deploy → Deploy latest commit **重新构建**前端。
   注意：改这个值只重启不生效，必须重新构建。

## 三、接通前后端（CORS，必须做，否则手机端登录会失败）

1. 回到 Render 后端服务的 Environment 页面，把 `USER_WEB_ORIGIN` 填成
   前端地址（例如 `https://sports-esports-user-web.onrender.com`，
   不要加斜杠、不要填 `*`）。
2. 点 Manual Deploy → Deploy latest commit（或重启服务）让后端生效。

   后端只放行这个 Origin，别的 Origin 调接口拿不到跨域头。

## 四、验证（在手机浏览器打开前端地址逐项核对）

- 首页 200，显示“暂无赛事”，底部导航 5 项齐全（比赛/电竞/模拟记录/客服/我的）。
- 打开 `https://<后端地址>/api/v1/events` 返回 `items:[] total:0`。
- 打开 `https://<后端地址>/api/v1/providers/status` 返回 `not_configured`。
- 管理员登录后调 `POST /api/admin/v1/odds` 返回 410 `manual_entry_disabled`。
- 注册→钱包 1000 虚拟积分→建工单 201，全流程通一次（测完删测试账号）。

## 五、免费档限制（要告诉用户的实话）

- **Render 免费 Web Service**：每月 750 实例小时（**两个免费服务共享这 750 小时**，
  不是每个服务各 750 小时）、512 MB 内存、0.1 CPU、无持久磁盘；
  **15 分钟无人访问会休眠，下次打开约等 1 分钟唤醒**；每月 500 构建分钟；
  封 SMTP 出站端口（找回密码邮件发不出去，仍报 `mail_sent:false`，这是诚实的）。
  - 小时数账：两个服务都 24 小时醒着，一个月要约 1440 小时，750 小时只够撑约 15 天；
    平时靠休眠省小时数（睡着不计小时）。小时数用完后，所有免费服务停到下个月 1 号。
  - **千万不要加定时 ping 保活**：保活会让服务一直醒着，烧光小时数。
  - **注意**：如果战绩 App 的后端也在同一个 Render 工作区跑免费服务，小时数也是共用的，
    部署前请先在 Render 仪表板看剩余小时数。
- **Render 免费 Postgres**：1 GB，创建 30 天后删除（+14 天宽限），数据会丢，只适合预览。
- **Neon 免费档**：每月 100 CU-hours、1 GB 存储、闲置 5 分钟缩零；
  无自动备份，需人工 `pg_dump`。
- **大陆访问**：Render 的默认域名在大陆访问可能不稳定或需 VPN，
  与战绩 App 的 Render 部署是同一个限制；正式上线需另配域名与加速。

## 六、以后怎么更新

- 改代码 → 推到 GitHub `main` 分支 → Render 自动重新部署。
  （Render 需在服务设置里确认 Auto-Deploy 已开启。）
- 后端环境变量改了 → Render 里改完点 Manual Deploy 或重启服务。
- 前端 `NEXT_PUBLIC_USER_API_BASE` 改了 → Render 里改完点 Manual Deploy
  （它是构建时写进页面的值，改完必须重新部署才生效）。

### 仪表板改动必须同步回仓库（2026-12-05 教训）

2026-12-05 首次部署时，有 3 处设置是直接在 Render 仪表板上手改才跑通的，
当时仓库里的 `render.yaml` 还是旧值——以后再按 Blueprint 同步会被覆盖回去。
这 3 处已同步回 `render.yaml`，以后只改仓库文件，不要再只改仪表板：

1. 前端 Build Command 改为 `npm install --include=dev && npm run build`——
   原来 `NODE_ENV=production` 会跳过 devDependencies，构建时找不到 tailwindcss。
2. 前端 Start Command 改为 `npm start`（即 `next start`，读 `$PORT`）——
   原来 `node .next/standalone/server.js` 在 Render 上 502 且页面无样式、无 JS 互动。
3. 前端加环境变量 `HOSTNAME=0.0.0.0`——standalone 默认绑容器主机名，
   Render 代理连不上。
4. 后端三项补齐（部署时仪表板上缺失后补上）：`USER_WEB_ORIGIN`=
   `https://sports-esports-user-web.onrender.com`、`PORT=10000`、
   `SPORTS_PROVIDER=static`。

**不要在 Render 仪表板上再按 Blueprint 同步**——同步会按仓库旧值覆盖，
只改仓库文件、推 main 即可。

## 七、本次不部署的部分

- admin-web（管理后台）：留在本地，不上 Render。
- 真实赔率/比分源：没买 Key，`ODDS_PROVIDER` 留空，后端返回 `not_configured`。
- 邮件通道：没配置，`MAIL_PROVIDER` 留空，找回密码报 `mail_sent:false`。
- Docker 部署路径（D1）：仍未验证，结论不变。
