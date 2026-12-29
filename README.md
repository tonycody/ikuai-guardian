# ikuai-guardian（爱快守护）

> 面向 **爱快（iKuai）4.0** 路由器的家庭网络与家长控制助手，提供设备上网管控、带宽限速、多周期时间策略、临时放行/宵禁、应用行为观测及完善的后台 RBAC 权限管理。

## 核心能力

- **设备识别与分组管理**：自动同步爱快在线/离线设备列表（IPv4/IPv6、MAC、主机名、实时速率），支持将多台设备归属到具体家庭成员（如“小明-平板/手机/电脑”）。
- **精细化网络控制**：
  - **网络通断控制**：一键断网/恢复、按时间表自动宵禁（基于爱快 MAC 访问控制 / 无线访问控制）。
  - **带宽与流量限速**：按设备配置上传/下载限速（Kbps），支持分时段差异化限速（如网课时段保证带宽、夜间降速）及每日流量/时长配额监控。
  - **应用与内容管控（进阶）**：支持基于爱快 L7 应用协议（如短视频、游戏）及 URL/域名黑名单进行分时段拦截。
- **多维度时间周期配置**：
  - **周期规则**：支持工作日、周末、自定义星期组合（`1234567`）及多时间段配置。
  - **日期规则**：支持寒暑假、考试周、节假日等特定日期区间覆盖。
  - **临时策略**：支持“临时放行 N 分钟（奖励时间）”与“立即断网 N 分钟”，到期自动恢复默认策略。
- **后台管理与权限控制（RBAC）**：
  - 完整的账号登录认证（JWT + Refresh Token）、密码安全加密与操作审计日志。
  - 支持 `super_admin`（超级管理员）、`parent`（家长/管控员）、`viewer`（只读成员）三级角色及成员设备范围隔离。
- **双层可靠性保障**：常规周期策略直接下发至爱快 4.0 原生规则与时间对象，**即使本助手服务离线，路由器依然可靠执行断网与限速**；助手负责动态临时放行、配额统计与规则状态对账。

## 技术选型概览

| 层次 | 选型方案 | 核心理由 |
| --- | --- | --- |
| **后端语言与框架** | Go 1.23+ / Gin / GORM / robfig/cron | 与 `ikuai-cli` 同源技术栈；单二进制低内存（~30MB），适合软路由/NAS/Docker 部署 |
| **前端语言与框架** | TypeScript / React 19 / Vite / Tailwind CSS / shadcn/ui | 桌面端后台 + 移动端快捷管控响应式体验，构建产物可 `embed` 内嵌进 Go 单文件 |
| **数据存储** | SQLite（默认，WAL 模式，纯 Go 驱动） / PostgreSQL（可选） | 零外部依赖开箱即用，支持无缝升级至 PostgreSQL |
| **身份与权限** | JWT (HS256) + Argon2id / Bcrypt + RBAC 中间件 | 安全无状态鉴权，细粒度接口与设备范围控制 |
| **部署与 CI/CD** | Docker Compose + GHCR + GitHub Actions | 推送 GitHub 自动构建 `linux/amd64` & `linux/arm64` 镜像至 GHCR，单容器极简部署 |

## 项目文档导航

| 文档 | 说明 |
| --- | --- |
| [01-prd.md](./docs/01-prd.md) | **产品需求文档（PRD）**：业务场景、用户角色、功能模块、核心流程、页面清单与迭代路线图 |
| [02-architecture.md](./docs/02-architecture.md) | **系统架构设计文档**：分层架构、双层控制引擎、核心时序图、数据模型（ER）、安全与部署架构 |
| [03-tech-stack-and-plan.md](./docs/03-tech-stack-and-plan.md) | **技术选型与详细技术方案**：语言与框架选型对比、爱快 4.0 SDK 适配层设计、规则命名与对账机制、前后端工程规范 |
| [04-ikuai-v4-api-catalog.md](./docs/04-ikuai-v4-api-catalog.md) | **爱快 4.0 全量接口清单与能力映射手册**：基于 `ikuai-cli` 梳理的全部 13 大模块 `/api/v4.0` 接口、参数契约、固件坑点及家长控制映射方案 |

## 项目目录规划

```text
ikuai-guardian/
├── .github/workflows/              # GitHub Actions CI/CD（自动构建并推送 GHCR 多架构镜像）
│   └── docker-publish.yml
├── docs/                           # 项目规划、架构、技术方案与爱快 4.0 接口文档
│   ├── 01-prd.md
│   ├── 02-architecture.md
│   ├── 03-tech-stack-and-plan.md
│   └── 04-ikuai-v4-api-catalog.md
├── backend/                        # Go 后端服务（API、调度引擎、爱快 4.0 SDK）
│   ├── cmd/server/                 # 服务入口
│   ├── internal/
│   │   ├── config/                 # 配置加载
│   │   ├── domain/                 # 领域模型（用户、设备、策略、时间表）
│   │   ├── handler/                # HTTP 控制器（Gin）
│   │   ├── middleware/             # JWT 认证、RBAC 鉴权、审计日志
│   │   ├── repository/             # 数据持久层（GORM + SQLite/PG）
│   │   ├── service/                # 核心业务与策略编排服务
│   │   ├── scheduler/              # 定时任务、临时放行、配额监控、规则对账
│   │   └── ikuai/                  # 爱快 4.0 REST API 客户端适配层
│   └── go.mod
├── frontend/                       # React + TypeScript 前端应用（桌面后台 + 移动快捷管控）
│   └── README.md
├── deploy/                         # 本地构建 Compose 与部署指南
│   ├── docker-compose.local.yml
│   └── README.md
├── Dockerfile                      # 多阶段跨平台容器镜像构建文件
├── docker-compose.yml              # 生产环境 Docker Compose（默认拉取 GHCR 镜像）
├── .dockerignore
├── .env.example
├── .gitignore
└── README.md
```

## 快速部署（Docker Compose + GHCR）

```bash
cp .env.example .env
# 修改 .env 中的 IG_SECRET_KEY 与 GHCR_OWNER
docker compose pull && docker compose up -d
```

更多说明（含本地构建与 GitHub Actions 推送 GHCR 流程）请查看 [deploy/README.md](./deploy/README.md)。

## 里程碑规划

- **Phase 1（架构与文档）**：完成爱快 4.0 全量接口梳理、PRD、架构设计与技术方案（当前已完成）。
- **Phase 2（MVP 核心闭环）**：完成后台登录与 RBAC、爱快 4.0 路由器对接、设备列表与成员绑定、一键断网/限速、基础时间周期策略下发。
- **Phase 3（进阶管控与观测）**：上线临时放行/宵禁倒计时、每日流量/时长配额、L7 应用/URL 黑名单拦截、设备流量与行为趋势图表。
- **Phase 4（体验与运维增强）**：移动端 PWA 适配、多路由器支持、规则漂移自动对账、Webhook/微信/Bark 通知推送。
