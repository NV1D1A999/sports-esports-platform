# 香港 VPS 部署说明（sports-platform 临时预览部署）

> 状态：**部署包已准备好并本地验证通过，但尚未部署到服务器。**
> 原因：Muse VM 无法直接 SSH 到 47.82.110.117（egress 代理会重置连接，
> 见 MEMORY.md），服务器管理只能走阿里云 Workbench 网页终端，
> 而准备部署包的子代理无法操作浏览器。**需要父代理开 Workbench 会话执行。**
>
> 部署目标（临时预览部署，HTTP，无域名、无 TLS，与 tracker 网页一致）：
>
> - 用户端（手机可打开）：`http://47.82.110.117/sports/`
> - 公开 API：`http://47.82.110.117/sports-api/`
> - 后端直连（仅本机）：`127.0.0.1:18080`；用户端直连（仅本机）：`127.0.0.1:13001`

## 一、部署包内容（`deploy/vps/`，共约 35MB）

| 文件 | 说明 |
| --- | --- |
| `sports-backend` | 后端 Go 二进制，Linux amd64 静态链接，11.6MB，服务器上不用装 Go |
| `user-web-standalone.tar.gz` | user-web 预构建 standalone（`server.js` + static + public），23MB，服务器上不用 `npm run build` |
| `migrations/` | 00008–00011（自包含；后端启动时自动应用） |
| `.env.vps.example` | 环境变量模板（只含占位值，无真实密钥） |
| `sports-backend.service` / `sports-userweb.service` | systemd 单元，带内存硬上限（后端 256M / 用户端 512M） |
| `caddy-sports-snippet` | Caddy 追加片段（已用 Caddy 2.9.1 真校验通过） |
| `deploy-vps.sh` | 部署脚本（Workbench 里以 root 执行） |
| `rollback-vps.sh` | 回滚脚本（`--purge` 才删库删文件） |

构建时 baked 进 user-web 的值（已验证在客户端 JS 里）：
`NEXT_BASE_PATH=/sports`、`NEXT_PUBLIC_BASE_PATH=/sports`、
`NEXT_PUBLIC_USER_API_BASE=http://47.82.110.117/sports-api`。

## 二、部署步骤（父代理在 Workbench 里做）

1. **上传**：把 `deploy/vps/` 整个目录传到服务器 `/root/sports-deploy/`
   （Workbench 的文件传输；不要用 `scp`，Muse VM 直连服务器不通）。
2. **执行**：`bash /root/sports-deploy/deploy-vps.sh`（root 身份）。
   如需指定超级管理员邮箱：`ADMIN_EMAIL=xxx@qq.com bash /root/sports-deploy/deploy-vps.sh`；
   不指定则用 `sports-admin@example.com`。
3. **脚本会做的事**（每一步失败都停下，不会硬上）：
   - ① 检查内存/磁盘/已监听端口；13001/18080 被占就退出。
   - ② 如无 PostgreSQL/Redis 则 `apt-get` 安装（小包，不构建）。
     Redis 限 64MB；tracker 不用 Redis，不影响 tracker。
   - ③ 建 `sports` 系统用户、独立库 `sports_esports` 与库用户 `sports_app`
     （与 tracker 的 Neon 库完全隔离）；密码/密钥现场随机生成，
     只写 `/opt/sports/.env`（600），不打印。
   - ④ 安装二进制与 standalone，拷迁移文件。
   - ⑤ 起 systemd 服务（带 MemoryMax），等 `/healthz` 与 `/sports` 就绪。
   - ⑥ 备份 Caddyfile，在 `:80` 站点块开头插入 sports 片段，
     `caddy validate` 通过才 `reload`，不过立即还原并退出。
   - ⑦ 对外验证：首页 200 含“暂无赛事”、manifest 200、
     赛事接口空列表、供应商 `not_configured`、手工录入赔率 410。
   - ⑧ 打印部署后内存快照与超级管理员初始密码（**只显示一次，请立即记录**）。
4. **验证**：手机打开 `http://47.82.110.117/sports/`，
   再按 `docs/DEVICE-CHECKLIST.md` 逐项验（现在能验的项见第五节）。
5. **回滚**（如有问题）：`bash /root/sports-deploy/rollback-vps.sh`
   （停服务、删 Caddy 片段并重载；不删库；`--purge` 才删库删文件）。

## 三、部署方案要点（为什么这样定）

- **只用已开放的 80 端口**：阿里云安全组只放行 22/80/443/ICMP，
  不新开端口、不改安全组。`/sports/` 与 `/sports-api/` 走现有 Caddy。
- **路径前缀，不抢 tracker 路由**：片段插在 `:80` 站点块最前面，
  优先于 tracker 的 catch-all；`/valorant-pro-tracker/*` 与 `/api/*` 不变。
- **`/sports/*` 不 strip、`/sports-api/*` 必须 strip**：
  Next.js 的 basePath 是应用自己路由的，反代原样转发才能找到页面；
  后端路由本身就是 `/api/v1/...`，必须去掉 `/sports-api` 前缀。
  （本地模拟验证时 strip 错过一次，首页 404，已修正并复验通过。）
- **小内存**：2 GiB VPS 上 tracker 已在跑；新增约后端 30MB +
  Next.js 约 200–300MB + Postgres 约 150MB + Redis 限 64MB，
  systemd 设了 MemoryMax 硬上限。部署脚本会打印部署前后 `free -m`；
  **如果部署后可用内存 < 400MB，优先停掉 sports-userweb 保 tracker**。
- **管理后台不部署**：只有 user-web + 后端上 VPS；admin-web 留本地。
  VPS 上的管理操作走 `http://47.82.110.117/sports-api/api/admin/v1/...`（curl 或以后再说）。

## 四、已知风险（部署前请知晓）

1. **服务器曾在 2026-12-04 18:20–21:01 冻住后自行恢复，原因未确认。**
   再加约 500MB 常驻服务有加重负载的风险；MemoryMax 是兜底，
   但不能保证不冻住。部署后请观察 tracker 是否正常，
   一旦 tracker 变慢/无响应，立即执行回滚脚本。
2. **VPS 上 tracker 后端的实际端口与 Caddyfile 原文不在本地记录里。**
   部署脚本先 `ss -tlnp` 列出全部监听端口再动手；Caddy 插入逻辑
   只认 `:80` / `47.82.110.117` 站点块，找不到就停下不改文件，
   并要求把 Caddyfile 贴回给 Muse 人工确认。
3. **HTTP 明文**：与 tracker 网页一致，临时预览可接受；正式部署需域名 + TLS。
4. **数据在 VPS 本地 Postgres 里**：VPS 重启/重装会丢数据（本地 VM 之前
   重启就丢过一次库）；正式部署前要加备份。本次只是预览，可接受。

## 五、部署后真机清单能验的项

`docs/DEVICE-CHECKLIST.md` 22 项中，部署后在手机上可验：
A4（Android 添加到主屏幕）、B1–B3（语言切换）、C1（底部导航点按）、
C3（Android 手势条）、D1–D2（键盘遮挡）、E2（详情空状态/过期赔率）、
E3（登录态无工单）、F1（注册/登录/退出）、G1–G2（工单提交全流程）。
仍不可验：A3（iOS 添加到主屏幕，需 iPhone）、A5（断网离线壳，需断网复测）、
C2（iOS 安全区，需 iPhone）、F3（邮件接通后重置，需 SMTP 配置）。

## 六、本地验证记录（2026-12-04 ~22:30 CST，本机）

验证栈：后端二进制 :18080（全新空库，迁移 00008–00011 自动应用）+
user-web standalone :13001 + 一个模拟 Caddy `handle/handle_path` 行为的
Go 反向代理 :18081。结果 12/12 通过：

| # | 检查 | 结果 |
| --- | --- | --- |
| V-1 | `go vet` + 后端交叉编译（静态链接 amd64） | 通过 |
| V-2 | user-web `tsc --noEmit` + `next build`（basePath=/sports，standalone） | 通过，10 页 |
| V-3 | 经代理 `/sports/` → 200，含“暂无赛事”，底部导航 5 项链接前缀正确 | 通过 |
| V-4 | `/sports/sports`、`/sports/esports`、`/sports/me`、`/sports/support`、`/sports/simulated` | 全部 200 |
| V-5 | `/sports/manifest.webmanifest` → start_url/scope/icons 均为 `/sports/...` | 通过 |
| V-6 | `/sports-api/api/v1/events` → `items:[] total:0` | 通过 |
| V-7 | `/sports-api/api/v1/providers/status` → `not_configured` + noop | 通过 |
| V-8 | CORS：白名单 Origin 有 `Access-Control-Allow-Origin`，恶意 Origin 没有 | 通过 |
| V-9 | 管理员登录后 `POST /odds`、`/markets`、`PATCH /events/{id}/score` | 全部 410 `manual_entry_disabled` |
| V-10 | 用户注册 → 登录 → `/sim/wallet` 1000 虚拟积分、`/sim/stats` 一致 | 通过 |
| V-11 | 用户经代理建工单 → 201，`status=open` | 通过 |
| V-12 | Caddy 片段：模拟 tracker Caddyfile 插入后 `caddy validate`（Caddy 2.9.1） | 通过；中途修掉一个 `handle` 多路径参数的真 bug |

本地验证用的测试库 `sports_vps_verify` 与测试账号已清理；本机原有
`:3001`/`:8080` 服务与 `sports_esports_admin` 库未动。
注意：本次构建后工作区的 `.next` 是 VPS 构建（API 地址指向服务器），
本地预览需用 `NEXT_PUBLIC_USER_API_BASE=http://127.0.0.1:8080 npm run build`
重建一次（不带 basePath）再启动，见 TEST-REPORT.md 本节末尾。
