#!/bin/bash
# ============================================================================
# sports-platform 香港 VPS 部署脚本（在阿里云 Workbench 网页终端里以 root 执行）
#
# 前置条件（执行本脚本的人负责）：
#   1. 把 deploy/vps/ 整个目录上传到服务器的 /root/sports-deploy/
#      （sports-backend、user-web-standalone.tar.gz、migrations/、
#       .env.vps.example、两个 .service、caddy-sports-snippet、
#       deploy-vps.sh、rollback-vps.sh、DEPLOY-VPS.md）
#   2. 以 root 身份执行：bash /root/sports-deploy/deploy-vps.sh
#
# 本脚本绝不碰 tracker 的东西：
#   - 不停、不改 tracker 后端（/root/tracker-backend）与网页（/var/www/tracker-web）
#   - 不碰 tracker 的数据库（Neon 托管库）；新建独立本地库 sports_esports
#   - 不改 Caddyfile 里已有的任何一行，只在 :80 站点块开头插入 sports 片段，
#     改前备份、改后 caddy validate，校验不过立即还原并退出
#   - 全程不用大构建：后端是预编译二进制，user-web 是预构建 standalone，
#     服务器上只装 postgresql + redis-server（小包），不跑 npm build、不跑 Gradle
#
# 对外地址（临时预览部署，HTTP，无域名、无 TLS，与 tracker 网页一致）：
#   用户端：http://47.82.110.117/sports/
#   公开 API：http://47.82.110.117/sports-api/  （CORS 只放 http://47.82.110.117）
# ============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
INSTALL_DIR=/opt/sports
CADDYFILE=/etc/caddy/Caddyfile

echo "== 0. 身份与前置检查 =="
[ "$(id -u)" = "0" ] || { echo "必须以 root 执行"; exit 1; }
for f in sports-backend user-web-standalone.tar.gz caddy-sports-snippet sports-backend.service sports-userweb.service; do
  [ -e "$SCRIPT_DIR/$f" ] || { echo "缺少文件：$SCRIPT_DIR/$f，先把 deploy/vps/ 上传到服务器"; exit 1; }
done
[ -d "$SCRIPT_DIR/migrations" ] || { echo "缺少 migrations/ 目录"; exit 1; }
command -v node >/dev/null || { echo "服务器上没有 node（tracker 后端需要 Node 22，正常应已安装）；请先装 Node >= 18 再继续"; exit 1; }
node --version
command -v caddy >/dev/null || { echo "服务器上没有 caddy；请先确认 tracker 的 Caddy 还在再继续"; exit 1; }
caddy version

echo "== 1. 内存 / 磁盘 / 端口（部署前快照） =="
free -m
df -h / /opt 2>/dev/null | head -5
echo "--- 已监听端口（tracker 的端口绝不能动）---"
ss -tlnp
for p in 13001 18080; do
  if ss -tln | grep -q ":$p "; then echo "端口 $p 已被占用，停止部署（请换端口或先查清占用者）"; exit 1; fi
done
echo "端口 13001 / 18080 空闲"

echo "== 2. 安装 PostgreSQL + Redis（如已安装则跳过） =="
export DEBIAN_FRONTEND=noninteractive
if ! command -v psql >/dev/null; then apt-get update -qq && apt-get install -y -qq postgresql; else echo "PostgreSQL 已安装"; fi
if ! command -v redis-server >/dev/null; then apt-get install -y -qq redis-server; else echo "Redis 已安装"; fi
systemctl enable --now postgresql redis-server || true
systemctl is-active --quiet postgresql || systemctl start postgresql
systemctl is-active --quiet redis-server || systemctl start redis-server
# Redis 限 64MB：tracker 不用 Redis，改这里不影响 tracker
if ! grep -q "^maxmemory " /etc/redis/redis.conf 2>/dev/null; then
  echo "maxmemory 64mb" >> /etc/redis/redis.conf
  echo "maxmemory-policy allkeys-lru" >> /etc/redis/redis.conf
  systemctl restart redis-server 2>/dev/null || service redis-server restart || true
fi
redis-cli ping

echo "== 3. 建 sports 专用系统用户与数据库（与 tracker 隔离） =="
id sports >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin sports
mkdir -p "$INSTALL_DIR/backend" "$INSTALL_DIR/user-web" "$INSTALL_DIR/migrations" "$INSTALL_DIR/backups"
# 密码与密钥：现场随机生成，只写进 /opt/sports/.env（600），不打印到日志
PG_PASS="$(openssl rand -base64 24 | tr -d '/+=' | head -c 24)"
JWT_SECRET="$(openssl rand -hex 32)"
ADMIN_PASS="$(openssl rand -base64 18)"
ADMIN_EMAIL="${ADMIN_EMAIL:-sports-admin@example.com}"
PG_PASS_ESC="${PG_PASS//\'/\'\'}"
# 以 postgres 身份跑 psql（有 sudo 用 sudo，没有用 su）
pg() {
  if command -v sudo >/dev/null 2>&1; then sudo -u postgres psql "$@";
  else su postgres -c "psql $(printf '%q ' "$@")"; fi
}
pg -tAc "SELECT 1 FROM pg_roles WHERE rolname='sports_app'" | grep -q 1 \
  || pg -c "CREATE ROLE sports_app LOGIN PASSWORD '$PG_PASS_ESC'"
pg -tAc "SELECT 1 FROM pg_database WHERE datname='sports_esports'" | grep -q 1 \
  || pg -c "CREATE DATABASE sports_esports OWNER sports_app"
# URL 编码密码里的特殊字符（部署验证时遇到过未编码导致连接失败）
PG_PASS_ENC="$(python3 -c 'import urllib.parse,sys; print(urllib.parse.quote(sys.argv[1], safe=""))' "$PG_PASS")"

cat > "$INSTALL_DIR/.env" <<EOF
POSTGRES_USER=sports_app
POSTGRES_PASSWORD=$PG_PASS
POSTGRES_DB=sports_esports
DATABASE_URL=postgres://sports_app:${PG_PASS_ENC}@127.0.0.1:5432/sports_esports?sslmode=disable
REDIS_ADDR=127.0.0.1:6379
PORT=18080
MIGRATIONS_DIR=/opt/sports/migrations
BACKUP_DIR=/opt/sports/backups
JWT_SECRET=$JWT_SECRET
USER_WEB_ORIGIN=http://47.82.110.117
ADMIN_WEB_ORIGIN=
ADMIN_INIT_EMAIL=$ADMIN_EMAIL
ADMIN_INIT_PASSWORD=$ADMIN_PASS
ODDS_PROVIDER=
ODDS_API_KEY=
ODDS_BASE_URL=
ODDS_SPORT_KEYS=
MAIL_PROVIDER=
SMTP_HOST=
SMTP_PORT=
SMTP_USER=
SMTP_PASS=
SMTP_FROM=
MAIL_RESET_URL_BASE=
EOF
chmod 600 "$INSTALL_DIR/.env"
chown -R sports:sports "$INSTALL_DIR"

echo "== 4. 安装后端二进制 + user-web standalone + 迁移 =="
cp "$SCRIPT_DIR/sports-backend" "$INSTALL_DIR/backend/sports-backend"
chmod 755 "$INSTALL_DIR/backend/sports-backend"
rm -rf "$INSTALL_DIR/user-web"
mkdir -p "$INSTALL_DIR/user-web"
tar -xzf "$SCRIPT_DIR/user-web-standalone.tar.gz" -C "$INSTALL_DIR/user-web"
cp "$SCRIPT_DIR"/migrations/*.sql "$INSTALL_DIR/migrations/"
chown -R sports:sports "$INSTALL_DIR"
ls -la "$INSTALL_DIR/backend" "$INSTALL_DIR/user-web" | head -20

echo "== 5. systemd 服务（带内存硬上限） =="
cp "$SCRIPT_DIR/sports-backend.service" /etc/systemd/system/
cp "$SCRIPT_DIR/sports-userweb.service" /etc/systemd/system/
systemctl daemon-reload
systemctl enable sports-backend sports-userweb
systemctl restart sports-backend
for i in $(seq 1 30); do curl -fsS http://127.0.0.1:18080/healthz >/dev/null 2>&1 && break; sleep 1; done
curl -fsS http://127.0.0.1:18080/healthz && echo " <- 后端 /healthz OK"
systemctl restart sports-userweb
for i in $(seq 1 30); do curl -fsS -o /dev/null http://127.0.0.1:13001/sports >/dev/null 2>&1 && break; sleep 1; done
curl -fsS -o /dev/null -w "user-web 直连 :13001/sports/ -> %{http_code}\n" http://127.0.0.1:13001/sports

echo "== 6. Caddy：备份、插入 sports 片段、校验、重载 =="
cp "$CADDYFILE" "$CADDYFILE.bak-$(date +%Y%m%d-%H%M%S)"
if grep -q "BEGIN sports-platform" "$CADDYFILE"; then
  echo "Caddyfile 里已有 sports 片段，跳过插入"
else
  python3 - "$CADDYFILE" "$SCRIPT_DIR/caddy-sports-snippet" <<'PYEOF'
import sys, re
caddyfile, snippet_path = sys.argv[1], sys.argv[2]
text = open(caddyfile).read()
snippet = open(snippet_path).read()
# 找到 :80 / 47.82.110.117 站点块的开头大括号，把片段插在块内最前面
m = re.search(r'(?m)^(\s*(?:http://47\.82\.110\.117|47\.82\.110\.117|:80|http://:80)\s*\{)\s*$', text)
if not m:
    print("在 Caddyfile 里没找到 :80 / 47.82.110.117 站点块，停止，不改文件。")
    print("请把当前 Caddyfile 贴回给 Muse，由人工确认插入位置。")
    sys.exit(2)
text = text[:m.end()] + "\n" + snippet.rstrip("\n") + text[m.end():]
open(caddyfile, "w").write(text)
print("sports 片段已插入站点块开头")
PYEOF
fi
caddy validate --config "$CADDYFILE" --adapter caddyfile || {
  echo "Caddy 校验失败，正在还原备份并退出（tracker 不受影响）"
  LATEST_BAK="$(ls -t "$CADDYFILE".bak-* | head -1)"
  cp "$LATEST_BAK" "$CADDYFILE"
  caddy validate --config "$CADDYFILE" --adapter caddyfile
  exit 1
}
systemctl reload caddy
echo "Caddy 已重载"

echo "== 7. 对外验证（走 Caddy :80，与手机看到的一致） =="
curl -fsS http://127.0.0.1/sports/ -o /tmp/sports-home.html -w "首页 http://47.82.110.117/sports/ -> %{http_code}\n"
grep -q "暂无赛事" /tmp/sports-home.html && echo "首页含“暂无赛事” OK"
curl -fsS -o /dev/null -w "manifest -> %{http_code}\n" http://127.0.0.1/sports/manifest.webmanifest
curl -fsS http://127.0.0.1/sports-api/api/v1/events | grep -q '"total":0' && echo "公开赛事接口空列表 OK"
curl -fsS http://127.0.0.1/sports-api/api/v1/providers/status | grep -q 'not_configured' && echo "供应商状态 not_configured OK"
TOKEN="$(curl -fsS -X POST http://127.0.0.1/sports-api/api/admin/v1/auth/login -H 'Content-Type: application/json' -d "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$ADMIN_PASS\"}" | python3 -c "import sys,json; print(json.load(sys.stdin)['data']['access_token'])")"
CODE="$(curl -s -o /dev/null -w "%{http_code}" -X POST http://127.0.0.1/sports-api/api/admin/v1/odds -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{}')"
[ "$CODE" = "410" ] && echo "手工录入赔率仍 410 OK" || { echo "手工录入赔率返回 $CODE（预期 410），请检查"; exit 1; }

echo
echo "== 部署后内存快照 =="
free -m
echo
echo "=============================================================="
echo "部署完成（临时预览部署，HTTP，未配域名/TLS）"
echo "用户端（手机可打开）：http://47.82.110.117/sports/"
echo "公开 API：http://47.82.110.117/sports-api/"
echo "超级管理员邮箱：$ADMIN_EMAIL"
echo "超级管理员初始密码（只显示这一次，请立即记录，首次登录后改密并启用 TOTP）："
echo "$ADMIN_PASS"
echo "管理后台未部署到 VPS；管理操作请用本地 admin-web 或 curl 调 sports-api。"
echo "回滚：bash /root/sports-deploy/rollback-vps.sh"
echo "=============================================================="
