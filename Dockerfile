# syntax=docker/dockerfile:1

# -----------------------------------------------------------------------------
# Stage 1: 前端静态资源构建
# -----------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder

WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY frontend/ ./
RUN npm run build

# -----------------------------------------------------------------------------
# Stage 2: Go 后端静态编译（内嵌前端产物，支持 linux/amd64, linux/arm64）
# -----------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS backend-builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=0.1.0
ARG COMMIT=none

WORKDIR /src/backend

COPY backend/go.mod backend/go.sum* ./
RUN go mod download

COPY backend/ ./
RUN rm -rf ./web/dist && mkdir -p ./web/dist
COPY --from=frontend-builder /src/frontend/dist ./web/dist

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/ikuai-guardian \
    ./cmd/server

# -----------------------------------------------------------------------------
# Stage 3: 极简运行时镜像
# -----------------------------------------------------------------------------
FROM alpine:3.21

LABEL org.opencontainers.image.title="ikuai-guardian" \
      org.opencontainers.image.description="iKuai 4.0 Parental Control Assistant" \
      org.opencontainers.image.source="https://github.com/tonycody/ikuai-guardian" \
      org.opencontainers.image.licenses="MIT"

RUN apk add --no-cache ca-certificates tzdata su-exec \
    && addgroup -S guardian \
    && adduser -S -G guardian guardian \
    && mkdir -p /app/data \
    && chown -R guardian:guardian /app \
    && printf '#!/bin/sh\nset -e\nmkdir -p /app/data\nchown -R guardian:guardian /app/data 2>/dev/null || true\nif su-exec guardian test -w /app/data 2>/dev/null; then\n  exec su-exec guardian /app/ikuai-guardian "$@"\nelse\n  exec /app/ikuai-guardian "$@"\nfi\n' > /usr/local/bin/docker-entrypoint.sh \
    && chmod +x /usr/local/bin/docker-entrypoint.sh

WORKDIR /app
COPY --from=backend-builder --chown=guardian:guardian /out/ikuai-guardian /app/ikuai-guardian

ENV TZ=Asia/Shanghai \
    IG_ADDR=:18680 \
    IG_DB_DSN=/app/data/ikuai-guardian.db \
    IG_DEFAULT_ADMIN_USER=admin \
    IG_LOG_LEVEL=info

EXPOSE 18680
VOLUME ["/app/data"]

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
