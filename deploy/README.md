# 部署指南 — Docker Compose

本项目提供 `linux/amd64` 与 `linux/arm64` 多架构容器镜像（`ghcr.io/tonycody/ikuai-guardian`），支持一键通过 `docker compose` 部署到 NAS、软路由、树莓派或 Linux 服务器。

---

## 1. 使用预构建镜像快速部署（推荐）

```bash
# 1. 复制环境变量配置（可选，默认即可开箱使用）
cp .env.example .env

# 2. 拉取镜像并启动
docker compose pull
docker compose up -d

# 3. 查看运行日志
docker compose logs -f
```

> 默认镜像：`ghcr.io/tonycody/ikuai-guardian:latest`，可在 `.env` 中通过 `IMAGE_TAG` 锁定具体版本（例如 `IMAGE_TAG=0.1.0`）。
> `IG_SECRET_KEY` 留空时，首次启动会自动在 `./data/.jwt_secret` 生成并持久化 32 字节随机密钥，重启容器不丢失登录态与加密密钥。

---

## 2. 本地源码构建与调试

如需在本地直接构建镜像运行：

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.local.yml up --build -d
```

---

## 3. 版本发布与镜像构建（GitHub Actions）

工作流文件位于 [docker-publish.yml](../.github/workflows/docker-publish.yml)：

- **触发条件**：
  - 推送不带 `v` 前缀的语义化版本标签（例如 `git tag 0.1.0 && git push origin 0.1.0`）：自动构建多架构镜像并推送 `0.1.0`、`0.1`、`latest` 标签；
  - 支持在 GitHub Actions 页面手动触发（`workflow_dispatch`）；
  - 日常推送 `main` 分支不会触发镜像构建。
- **多架构支持**：通过 QEMU + Docker Buildx 同时构建 `linux/amd64` 与 `linux/arm64`。
- **权限说明**：直接使用仓库内置 `secrets.GITHUB_TOKEN`（`packages: write`），无需额外配置 Secret。
