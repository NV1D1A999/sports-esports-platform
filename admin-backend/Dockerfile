# syntax=docker/dockerfile:1
# Build stage
FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/admin-backend .

# Runtime stage: distroless static, non-root.
FROM gcr.io/distroless/static:nonroot
WORKDIR /app
COPY --from=build /out/admin-backend /app/admin-backend
# 迁移文件随镜像走（Render/Docker 部署时后端启动自动应用 00008–00011）。
# 迁移源头在仓库根目录 migrations/；本目录是它的部署用副本，保持一致。
COPY migrations /app/migrations
ENV MIGRATIONS_DIR=/app/migrations
# Backups directory (writable by nonroot). pg_dump is NOT present in this
# image by design: /settings/backup returns 501 honestly in that case.
USER nonroot:nonroot
EXPOSE 8080
ENV PORT=8080
ENTRYPOINT ["/app/admin-backend"]
