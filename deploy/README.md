# 部署与升级指南 — Docker Compose

本项目提供 `linux/amd64` 与 `linux/arm64` 多架构容器镜像（`ghcr.io/tonycody/ikuai-guardian`），支持一键通过 `docker compose` 部署到 NAS、软路由、树莓派或 Linux 服务器，默认监听端口 **`18680`**。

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

启动完成后访问 **`http://<宿主机IP>:18680`**，按首次引导设置 `admin` 密码即可使用。

> - 默认镜像：`ghcr.io/tonycody/ikuai-guardian:latest`，可在 `.env` 中通过 `IMAGE_TAG` 锁定具体版本（例如 `IMAGE_TAG=0.2.0`）。
> - `IG_SECRET_KEY` 留空时，首次启动会自动在 `./data/.jwt_secret` 生成并持久化 32 字节随机密钥，重启或升级容器不丢失登录态与加密凭据。
> - 容器启动脚本会自动通过 `su-exec` 修复 `./data` 挂载目录权限，避免宿主机目录属主为 `root` 时导致 SQLite 无法写入。

---

## 2. 平滑升级与数据备份

### 2.1 在线升级（完全兼容旧版数据）
保持原有 `./data` 挂载目录不变，直接拉取最新镜像并重建容器即可：

```bash
docker compose pull && docker compose up -d
```

- 后端启动时自动执行 GORM `AutoMigrate`，新增表（如 `home_assistant_configs`）会自动创建，已有表与历史规则配置（JSON 演进）完全向后兼容，**无需人工执行 SQL 迁移**。
- 升级后如需清理旧悬空镜像：`docker image prune -f`。

### 2.2 数据备份与迁移
所有持久化数据均位于挂载目录 `./data` 下：
- `./data/ikuai-guardian.db`（含 `-wal` / `-shm`）：SQLite 数据库（路由器、设备、规则、节假日、HA 配置、审计日志）；
- `./data/.jwt_secret`：JWT 签名与 AES-256-GCM 凭据加密密钥（**务必与数据库一同备份**，否则备份恢复后无法解密已保存的路由与 HA 令牌）。

建议停服后打包备份整个 `./data` 目录：
```bash
docker compose stop && tar -czf ikuai-guardian-data-backup.tar.gz ./data && docker compose start
```

---

## 3. 局域网连通性说明（爱快路由 & Home Assistant）

- 本容器以 `bridge` 模式运行，对外暴露 `18680:18680`。
- 若 Home Assistant 或爱快路由器与本容器部署在同一台宿主机/NAS 上，请填写**宿主机的局域网 IP**（如 `http://10.10.10.2:8123`），不要填写 `127.0.0.1` 或 `localhost`（容器内 `127.0.0.1` 指向容器自身）。

---

## 4. 本地源码构建与调试

如需在本地直接构建镜像运行：

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.local.yml up --build -d
```

---

## 5. 版本发布与镜像构建（GitHub Actions）

工作流文件位于 [docker-publish.yml](../.github/workflows/docker-publish.yml)：

- **触发条件**：
  - 推送不带 `v` 前缀的语义化版本标签（例如 `git tag -a 0.2.0 -m "Release 0.2.0" && git push origin 0.2.0`）：自动构建多架构镜像并推送 `0.2.0`、`0.2`、`latest` 标签；
  - 支持在 GitHub Actions 页面手动触发（`workflow_dispatch`）；
  - 日常推送 `main` 分支不会触发镜像构建。
- **多架构支持**：通过 QEMU + Docker Buildx 同时构建 `linux/amd64` 与 `linux/arm64`。
- **权限说明**：直接使用仓库内置 `secrets.GITHUB_TOKEN`（`packages: write`），无需额外配置 Secret。
