# 部署用副本：与仓库根目录 `migrations/` 的 00008–00011 保持一致。
# 后端在 Render（render.yaml，MIGRATIONS_DIR=./migrations）与 Docker
#（Dockerfile，MIGRATIONS_DIR=/app/migrations）部署时从这里读取迁移。
# 改迁移时两边一起改，不要只改一边。
