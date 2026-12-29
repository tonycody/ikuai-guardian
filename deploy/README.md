# 部署指南 — Docker Compose & GHCR

本项目支持通过 **GitHub Actions** 自动构建多架构（`linux/amd64`、`linux/arm64`）容器镜像并推送到 **GitHub Container Registry (GHCR)**，支持一键通过 `docker compose` 部署到 NAS、软路由、树莓派或 Linux 服务器。

---

## 1. 使用 GHCR 镜像快速部署（推荐）

```bash
# 1. 复制环境变量配置并修改密钥（IG_SECRET_KEY）
cp .env.example .env

# 2. 拉取最新 GHCR 镜像并启动
docker compose pull
docker compose up -d

# 3. 查看运行日志
docker compose logs -f
```

> 默认镜像地址：`ghcr.io/<GHCR_OWNER>/ikuai-guardian:latest`（可在 `.env` 中通过 `GHCR_OWNER` 与 `IMAGE_TAG` 自定义，例如锁定版本 `IMAGE_TAG=0.1.0`）。

---

## 2. 本地源码构建与调试

如需在本地直接构建镜像运行：

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.local.yml up --build -d
```

---

## 3. GitHub Actions 自动构建与推送 GHCR 说明

工作流文件位于 [docker-publish.yml](../.github/workflows/docker-publish.yml)：

- **触发条件**：
  - 推送到 `main` 分支：构建并推送 `latest`、`main`、`sha-<short>` 标签；
  - 推送语义化版本标签（如 `0.1.0`，不带 `v` 前缀）：构建并推送 `0.1.0`、`0.1`、`sha-<short>` 标签；
  - 提交指向 `main` 的 Pull Request：仅执行构建校验，不推送镜像；
  - 支持在 GitHub Actions 页面手动触发（`workflow_dispatch`）。
- **多架构支持**：通过 QEMU + Docker Buildx 同时构建 `linux/amd64` 与 `linux/arm64`。
- **鉴权方式**：直接使用仓库内置 `secrets.GITHUB_TOKEN`（已在 workflow 中声明 `packages: write` 权限），无需手动配置额外 Secret。
- **首次推送后公开镜像（可选）**：
  - 首次推送完成后，进入 GitHub 仓库右侧 **Packages** -> 选择 `ikuai-guardian` -> **Package settings** -> 将可见性调整为 **Public**，即可免登录直接 `docker compose pull`；若保持私有，部署机需先执行 `docker login ghcr.io`。
