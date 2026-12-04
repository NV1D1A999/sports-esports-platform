#!/bin/bash
# ============================================================================
# sports-platform 香港 VPS 回滚脚本（在阿里云 Workbench 网页终端里以 root 执行）
# 用法：bash /root/sports-deploy/rollback-vps.sh [--purge]
#   默认：停掉并禁用两个 sports 服务，从 Caddyfile 里删掉 sports 片段并重载，
#         tracker 不受任何影响；/opt/sports 与数据库原样保留，可随时重装。
#   加 --purge：额外删除 /opt/sports 全部文件与 sports_esports 数据库
#         （删库不可恢复，执行前请确认；tracker 的 Neon 库不在本机，不会动到）。
# ============================================================================
set -euo pipefail
CADDYFILE=/etc/caddy/Caddyfile

systemctl stop sports-userweb sports-backend 2>/dev/null || true
systemctl disable sports-userweb sports-backend 2>/dev/null || true
rm -f /etc/systemd/system/sports-backend.service /etc/systemd/system/sports-userweb.service
systemctl daemon-reload

if grep -q "BEGIN sports-platform" "$CADDYFILE"; then
  cp "$CADDYFILE" "$CADDYFILE.bak-$(date +%Y%m%d-%H%M%S)"
  python3 - "$CADDYFILE" <<'PYEOF'
import sys, re
p = sys.argv[1]
text = open(p).read()
text2, n = re.subn(r'\n[ \t]*# BEGIN sports-platform.*?# END sports-platform[ \t]*\n', '\n', text, flags=re.S)
open(p, "w").write(text2)
print(f"已删除 {n} 处 sports 片段")
PYEOF
  caddy validate --config "$CADDYFILE" --adapter caddyfile
  systemctl reload caddy
  echo "Caddy 已还原并重载"
else
  echo "Caddyfile 里没有 sports 片段，无需还原"
fi

if [ "${1:-}" = "--purge" ]; then
  read -r -p "确认删除 /opt/sports 与 sports_esports 数据库吗？输入 YES 继续：" ans
  [ "$ans" = "YES" ] || { echo "已取消删除"; exit 0; }
  if command -v sudo >/dev/null 2>&1; then sudo -u postgres psql -tAc "DROP DATABASE IF EXISTS sports_esports;"; sudo -u postgres psql -tAc "DROP ROLE IF EXISTS sports_app;";
  else su postgres -c "psql -tAc 'DROP DATABASE IF EXISTS sports_esports;'"; su postgres -c "psql -tAc 'DROP ROLE IF EXISTS sports_app;'"; fi
  rm -rf /opt/sports
  echo "已删除 /opt/sports 与数据库"
fi

echo "回滚完成。tracker 服务未动；请 curl 验证："
echo "  curl -s -o /dev/null -w '%{http_code}\n' http://47.82.110.117/valorant-pro-tracker/"
echo "  curl -s -o /dev/null -w '%{http_code} (预期 404)\n' http://47.82.110.117/sports/"
