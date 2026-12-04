# 免费部署指南（Vercel + Render + Postgres）

> 状态：代码已推到 GitHub 仓库 `NV1D1A999/sports-esports-platform`（公开）。
> 香港阿里云 VPS 只给 VALORANT 战绩 App 用，本平台不部署在那里。
> 本指南不买任何付费服务、不接真实赔率源、手工录入赔率保持关闭（410）。

## 架构

| 部分 | 平台 | 免费档 |
| --- | --- | --- |
| 用户端 user-web（手机打开的页面） | Vercel Hobby | 免费 |
| 后端 admin-backend（Go，含公开 `/api/v1` 与管理 `/api/admin/v1`） | Render 免费 Web Service | 免费 |
| 数据库 Postgres | Render 免费 Postgres（30 天无活动删除）或 Neon 免费档（推荐，用户已有 Neon 账号） | 免费 |

管理后台 admin-web 本次不部署，留在本地；VPS 上的管理操作以后再说。

## 一、后端部署到 Render（先做，拿到 API 地址后才能配前端）

1. 打开 Render 仪表板，用已有的 Render 账号登录（战绩 App 后端 1.2.12 已在 Render 上，就是同一个账号）。
2. New → Web Service → 从 GitHub 仓库 `NV1D1A999/sports-esports-platform` 创建。
   如果仓库是新建的，先在 Render 里点 GitHub 连接授权（只授权这一个仓库）。
3. Render 检测到仓库根目录的 `render.yaml`（Blueprint）后，按提示创建：
   - 服务名 `sports-esports-backend`，环境 Go，免费档（Free）。
   - 数据库 `sports-esports-db`，免费档（Free）。
   - `JWT_SECRET` 与 `ADMIN_INIT_PASSWORD` 由 Render 自动生成（`generateValue`），
     生成后去 Environment 页面复制保存好——初始管理员密码只在部署日志里出现一次，
     部署完请立即登录管理后台改掉（管理后台本次未部署，改密等 admin-web 上线后再做；
     也可以先用 `curl` 调管理接口改）。
   - `ADMIN_INIT_EMAIL` 默认 `admin@example.com`，可改成自己的邮箱。
4. 数据库二选一（只能选一个填 `DATABASE_URL`）：
   - **A. Render 免费 Postgres**：Blueprint 已自动把连接串填进 `DATABASE_URL`，
     什么都不用做。限制：30 天无活动会被 Render 删除，数据会丢——只适合预览。
   - **B. Neon 免费档（推荐）**：用已有的 Neon 账号（项目 `valorant-pro-tracker`，
     新加坡区）新建一个数据库（例如 `sports_esports`），把连接串（带 `sslmode=require`）
     粘贴到 Render 服务的 `DATABASE_URL` 环境变量，覆盖 Blueprint 的值。
     Neon 免费：每月 100 CU-hours、1 GB 存储、闲置 5 分钟缩零（首次查询慢几秒），
     无自动备份（重要数据请定期 `pg_dump` 人工备份）。
5. 点 Manual Deploy → Deploy latest commit，等构建完成。
   后端启动时自动应用迁移 00008–00011（`MIGRATIONS_DIR=./migrations`，
   迁移文件在仓库 `admin-backend/migrations/`），建好所有表并创建初始超级管理员。
6. 记下后端地址，例如 `https://sports-esports-backend.onrender.com`。
   打开 `https://<后端地址>/healthz` 应返回 ok；
   打开 `https://<后端地址>/api/v1/providers/status` 应返回
   `status: not_configured`（无数据源，如实显示）。

## 二、前端部署到 Vercel（后做，需要后端地址）

1. 先在 Muse 里连接 Vercel（见 `vercel authorize-url` 给出的连接链接，
   用 GitHub 账号 NV1D1A999 登录授权），或直接在 Vercel 仪表板登录。
2. Vercel → Add New → Project → Import Git Repository → 选
   `NV1D1A999/sports-esports-platform`。
3. **Root Directory 填 `user-web`**（仓库里还有后端与管理后台，只部署用户端）。
   Framework Preset 选 Next.js，Build Command 默认 `next build`，不用改。
4. 环境变量（Environment Variables，Production 全选）只填一个：
   - `NEXT_PUBLIC_USER_API_BASE` = `https://<后端地址>`（上一步 Render 的地址，
     **末尾不要加斜杠**，例如 `https://sports-esports-backend.onrender.com`）。
   - 不用填 `NEXT_BASE_PATH`（Vercel 部署在根路径，留空即可）。
5. 点 Deploy，等构建完成，拿到前端地址，例如
   `https://sports-esports-platform.vercel.app`。

## 三、接通前后端（CORS，必须做，否则手机端登录会失败）

1. 回到 Render 后端服务的 Environment 页面，把 `USER_WEB_ORIGIN` 填成
   Vercel 的前端地址（例如 `https://sports-esports-platform.vercel.app`，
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

- **Render 免费 Web Service**：每月 750 实例小时、512 MB 内存、无持久磁盘；
  **15 分钟无人访问会休眠，下次打开约等 1 分钟唤醒**；每月 500 构建分钟；
  封 SMTP 出站端口（找回密码邮件发不出去，仍报 `mail_sent:false`，这是诚实的）。
- **Render 免费 Postgres**：30 天无活动删除，数据会丢，只适合预览。
- **Neon 免费档**：每月 100 CU-hours、1 GB 存储、闲置 5 分钟缩零；
  无自动备份，需人工 `pg_dump`。
- **Vercel Hobby**：个人免费项目，每月 100 GB 带宽；构建分钟有限额，
  超了会停建（本项目构建约 1–2 分钟一次）。
- **大陆访问**：Vercel 与 Render 的默认域名在大陆访问可能不稳定或需 VPN，
  与战绩 App 的 Render 部署是同一个限制；正式上线需另配域名与加速。

## 六、以后怎么更新

- 改代码 → 推到 GitHub `main` 分支 → Vercel 与 Render 自动重新部署。
  （Render 需在服务设置里确认 Auto-Deploy 已开启；Vercel 默认开启。）
- 后端环境变量改了 → Render 里改完点 Manual Deploy 或重启服务。
- 前端 `NEXT_PUBLIC_USER_API_BASE` 改了 → Vercel 里改完点 Redeploy
  （它是构建时写进页面的值，改完必须重新部署才生效）。

## 七、本次不部署的部分

- admin-web（管理后台）：留在本地，不上 Vercel/Render。
- 真实赔率/比分源：没买 Key，`ODDS_PROVIDER` 留空，后端返回 `not_configured`。
- 邮件通道：没配置，`MAIL_PROVIDER` 留空，找回密码报 `mail_sent:false`。
- Docker 部署路径（D1）：仍未验证，结论不变。
