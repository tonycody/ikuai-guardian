# ikuai-guardian（爱快守护）

> 面向 **爱快（iKuai）4.0** 路由器的多路由家长控制与上网时段管理助手，提供路由器+设备统一纳管、允许/禁止双模式规则、工作日/节假日/自定义区间控制、可选计时循环（累计/关机清零/强制休息）、中国法定节假日自动同步、严格逆向规则清理与行为审计中心。

## 核心能力

- **多爱快 4.0 路由器纳管**：支持添加、编辑、删除多台爱快 4.0 路由器，设置默认路由；API Bearer Token 使用 **AES-256-GCM 加密落库**；一键测试连通性并自动校验爱快 MAC 过滤模式（检测白名单模式 `acl_mac=1` 时自动告警）。
- **路由器 + 设备维度管理**：从指定爱快路由器实时发现并认领在线/离线终端；支持**设备级启用/停用总开关**（停用时立即暂停该设备所有爱快规则，启用时实时生效）。
- **统一四段式规则配置（支持编辑与实时预览）**：
  1. **控制模式**：
     - **允许上网模式（默认断网）**：除命中日期+时段外全天断网，命中时允许上网；
     - **禁止上网模式（默认有网）**：平时正常上网，命中日期+时段时自动断网；
     - 同一设备可叠加多条规则（如工作日规则 + 节假日规则 + 特殊禁网规则），引擎按设备级协同聚合，不互相冲突。
  2. **适用日期**：自由多选 **工作日**、**节假日**、**自定义日期区间**（如寒暑假、考试周）。
  3. **生效时段**：支持 **全天** 或 **指定时间段**（含跨午夜时段，次日凌晨段按前一天节假日属性准确判定）。
  4. **可选计时循环**：按需勾选开启「连续使用 N 分钟 → 强制断网休息 M 分钟」；中途关闭/待机不足 M 分钟再开继续累加，达到或超过 M 分钟再开自动清零从头计算；支持自定义活跃流量阈值（KB/s）。
  5. **爱快规则透明化**：创建/编辑时实时展示将对爱快生成的 `tagname`、MAC 规则与执行机制，并支持点击规则卡片直达爱快后台 MAC 访问控制页面。
- **中国法定节假日自动同步**：内置 `holiday-cn` 多 CDN 源每日自动同步（含法定放假与周末调休上班），支持手动微调覆盖；清单变化后自动重评估全部运行中的规则。
- **规则隔离与严格逆向清理**：
  - 本系统在爱快侧创建的规则统一使用 `ig_` 命名空间（`ig_<mac后6位>_<id>`），绝不触碰用户原有非 `ig_` 规则；
  - 删除路由器、删除设备或删除规则时，默认强制先逆向清理爱快远端对应规则并按 `ig_` 前缀扫尾，远端失败默认中止以防残留脏规则（支持显式确认强制删除）。
- **行为动态与审计中心**：
  - 自动记录 **规则执行动态**（进入强制休息、休息结束、进入/离开禁止时段、时长清零，含下次预计触发时间）与 **操作/登录审计**（操作人、IP、目标对象）；
  - 支持多维度筛选、CSV 导出与历史记录清理。
- **现代管理体验**：首次部署引导设置管理员密码（默认用户名 `admin`，支持 `IG_DEFAULT_ADMIN_USER` 自定义）；持久化 `.jwt_secret` 避免重启失效；支持「记住密码（30 天免登录）」；支持 **浅色 / 深色 / 跟随系统** 三态主题切换。

## 技术选型概览

| 层次 | 选型方案 | 核心理由 |
| --- | --- | --- |
| **后端语言与框架** | Go 1.23+ / Gin / GORM | 与 `ikuai-cli` 同源；单二进制低内存（~30MB），适合软路由/NAS/Docker 部署 |
| **前端语言与框架** | TypeScript / React 19 / Vite / Tailwind CSS v4 | 轻量响应式管理台，支持浅色/深色/跟随系统主题，静态产物通过 `embed.FS` 内嵌至后端二进制 |
| **数据存储** | SQLite（纯 Go `glebarez/sqlite`，WAL 模式） | 零 CGO、零外部依赖、开箱即用，数据持久化于 `./data/ikuai-guardian.db` |
| **安全与鉴权** | JWT (HS256) + Bcrypt + AES-256-GCM + RBAC | 密钥自动持久化至 `./data/.jwt_secret`，路由器 Token 加密存储，支持 30 天免登录 |
| **部署与 CI/CD** | Docker Compose + GHCR + GitHub Actions | 按无 `v` 语义化标签（如 `0.1.0`）或手动触发构建 `linux/amd64` & `linux/arm64` 多架构镜像 |

## 项目文档导航

| 文档 | 说明 |
| --- | --- |
| [01-prd.md](./docs/01-prd.md) | **产品需求文档（PRD）**：业务场景、角色权限、功能模块、四段式规则模型与界面信息架构 |
| [02-architecture.md](./docs/02-architecture.md) | **系统架构设计文档**：分层架构、设备级规则协同引擎、状态机时序、ER 数据模型与安全设计 |
| [03-tech-stack-and-plan.md](./docs/03-tech-stack-and-plan.md) | **技术选型与详细技术方案**：爱快 4.0 SDK 适配细节、规则命名规范、REST API 清单与测试策略 |
| [04-ikuai-v4-api-catalog.md](./docs/04-ikuai-v4-api-catalog.md) | **爱快 4.0 全量接口清单与实机验证手册**：基于 `ikuai-cli` 梳理的 13 大模块 `/api/v4.0` 接口与固件实测约束 |

## 项目目录结构

```text
ikuai-guardian/
├── .github/workflows/
│   └── docker-publish.yml          # 手动或打语义化标签（如 0.1.0）时构建并推送 GHCR 多架构镜像
├── docs/                           # PRD、架构设计、技术方案、爱快 4.0 接口清单
├── backend/                        # Go 后端服务（API、调度引擎、爱快 4.0 SDK、内嵌前端）
│   ├── cmd/server/main.go          # 服务入口、路由注册、引擎启停
│   ├── internal/
│   │   ├── config/                 # 环境变量与持久化 .jwt_secret 加载
│   │   ├── crypto/                 # AES-256-GCM 路由器 Token 加密/解密
│   │   ├── database/               # SQLite (WAL) 初始化与自动迁移
│   │   ├── domain/                 # 数据模型（User/Router/Device/Policy/WatchRestState/Holiday/AuditLog）
│   │   ├── handler/                # Gin HTTP 控制器（Setup/Auth/Router/Device/Policy/Holiday/Activity）
│   │   ├── middleware/             # JWT 认证、RBAC 角色鉴权
│   │   ├── scheduler/              # WatchRestEngine（15s 轮询状态机）& HolidaySyncer（节假日自动同步）
│   │   └── ikuai/                  # 爱快 4.0 REST API 客户端适配层（nil 清洗、MAC 规则 CRUD、ig_ 扫尾）
│   └── web/                        # embed.FS 内嵌前端构建产物
├── frontend/                       # React 19 + TypeScript + Vite + Tailwind CSS v4
│   └── src/
│       ├── lib/                    # API 客户端与主题管理（light/dark/system）
│       ├── components/             # 顶部状态栏与侧边导航布局（Layout）
│       └── pages/                  # Setup / Login / Dashboard / Devices / Holidays / Activities / Routers
├── deploy/                         # 本地构建 Compose 与部署指南
├── Dockerfile                      # 前后端多阶段跨平台构建
├── docker-compose.yml              # 生产环境 Docker Compose（默认拉取 GHCR 镜像）
└── .env.example
```

## 快速部署（Docker Compose + GHCR）

```bash
cp .env.example .env
# 按需修改 .env 中的 IG_SECRET_KEY / IG_DEFAULT_ADMIN_USER 等参数
docker compose pull && docker compose up -d
```

首次启动访问 `http://<宿主机IP>:18680`，按引导设置 `admin` 登录密码并添加第一台爱快 4.0 路由器即可开始使用。更多部署说明见 [deploy/README.md](./deploy/README.md)。
