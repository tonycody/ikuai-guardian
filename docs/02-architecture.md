# 系统架构设计文档 — ikuai-guardian

## 1. 架构设计原则

1. **双层管控（Router-Native + App-Orchestrated）**：
   - **路由器原生层**：周期性断网、周期性限速、L7/域名拦截直接编译为爱快 4.0 原生对象与规则，由路由器内核态实时执行，零额外延迟且断服不失效。
   - **应用编排层**：临时放行/临时断网倒计时、每日流量/时长配额统计、设备离线/在线状态聚合、多规则状态对账由助手后端调度引擎接管。
2. **规则隔离与严格逆向清理（铁律）**：
   - 所有由 `ikuai-guardian` 托管的爱快规则/对象统一以 `ig_` 为名称前缀（如 `ig_blk_<mac>_<id>`、`ig_qos_<mac>_<id>`、`ig_wr_<mac>_<id>`），确保与用户在爱快原生后台手动配置的规则彻底隔离，绝不误删误改非 `ig_` 规则。
   - **逆向对称原则**：凡是向爱快创建了任何规则/对象的操作，必须具备对应的逆向删除实现，防止路由器残留脏规则：
     - **删除路由器**：必须先逆向删除该路由器下全部受控设备的爱快规则，并按 `ig_` 前缀全量扫尾，再级联删除本地设备、规则与状态；
     - **删除设备**：必须先逆向删除该设备的全部爱快规则，并按 `ig_*_<mac>_*` 扫尾，再级联删除本地记录；
     - **删除规则**：必须先成功删除爱快对应规则再删本地记录；
     - **失败拦截保护**：若路由器离线导致远端清理失败，默认中止删除并报错提示，仅在用户显式确认 `force=true` 时才允许强制仅删除本地记录。
3. **声明式对账（Declarative Reconciliation）**：
   - 本地数据库作为家庭策略的唯一真实来源（Source of Truth），通过规则编译器将高层业务策略翻译为期望的爱快规则集，与路由器实际规则进行 Diff 对比后增量下发。
4. **单机轻量化部署**：
   - 前端静态资源通过 Go `embed.FS` 内嵌至后端二进制，配合 SQLite（WAL 模式）实现单文件/单容器运行，同时保留前后端分离部署与 PostgreSQL 扩展能力。

---

## 2. 整体系统架构图

```mermaid
flowchart TB
    subgraph Client["客户端层（桌面管理后台 / 手机浏览器）"]
        UI["React 19 + TypeScript SPA\n(Tailwind CSS + shadcn/ui)"]
    end

    subgraph Backend["ikuai-guardian 后端服务（Go / Gin）"]
        API["HTTP API 网关层\n(REST API + 静态资源托管)"]
        MW["中间件层\n(JWT 认证 / RBAC 鉴权 / 审计日志 / 限流)"]

        subgraph Core["核心业务服务层"]
            AuthSvc["用户与权限服务\n(Auth / RBAC)"]
            DeviceSvc["设备与成员服务\n(Device / Profile)"]
            PolicySvc["策略编译与管控服务\n(Policy Compiler)"]
            MonitorSvc["监控与统计服务\n(Traffic / App Insights)"]
        end

        subgraph Engine["后台调度与对账引擎"]
            OverrideJob["临时策略倒计时调度器\n(临时放行/临时断网恢复)"]
            QuotaJob["流量与时长配额采集器\n(定时轮询 + 超额熔断)"]
            ReconcileJob["规则状态对账器\n(防漂移 Diff & Sync)"]
        end

        SDK["爱快 4.0 API 适配层 (ikuai-sdk)\n(Bearer Auth / nil清洗 / PUT全量合并 / 重试)"]
        DB[("SQLite (WAL) / PostgreSQL\n策略、用户、设备、配额、审计")]
    end

    subgraph Router["爱快（iKuai）4.0 路由器"]
        IKAPI["iKuai Local REST API (/api/v4.0)"]
        subgraph Native["爱快原生执行引擎"]
            MAC["MAC 访问控制\n(security/mac-rules)"]
            QoS["MAC/IP 限速\n(network/qos/mac)"]
            TimeObj["时间对象\n(time-objects)"]
            L7["L7应用 & URL过滤\n(security/app-protocols, url-black)"]
            Mon["终端与流量监控\n(monitoring/*)"]
        end
    end

    UI -->|HTTPS / JSON| API
    API --> MW --> Core
    Core --> DB
    Engine --> DB
    Core --> SDK
    Engine --> SDK
    SDK -->|HTTPS Bearer Token| IKAPI
    IKAPI --> Native
```

---

## 3. 核心业务时序图

### 3.1 策略编译与下发流程（周期断网 + 限速）

```mermaid
sequenceDiagram
    actor Parent as 家长
    participant Web as 前端控制台
    participant Svc as PolicyService
    participant DB as SQLite/PG
    participant SDK as iKuai 4.0 SDK
    participant Router as 爱快 4.0 路由器

    Parent->>Web: 为设备配置周期规则（含跨午夜时段 & 限速）
    Web->>Svc: PUT /api/v1/devices/{id}/policies (JWT)
    Svc->>Svc: 校验 RBAC 权限 & 防误锁检查
    Svc->>Svc: 拆分跨午夜时间段，编译为目标爱快规则集
    Svc->>DB: 事务保存策略与期望映射关系
    Svc->>SDK: 同步时间对象 (POST/PUT /api/v4.0/time-objects)
    SDK->>Router: 请求爱快 API
    Router-->>SDK: 返回对象 ID / OK
    Svc->>SDK: Diff 并同步 MAC 断网规则 (/security/mac-rules)
    Svc->>SDK: Diff 并同步 MAC 限速规则 (/network/qos/mac)
    SDK->>Router: 执行增量 Create / Update / Delete
    Router-->>SDK: 返回结果（自动处理 nil JSON 清洗）
    Svc->>DB: 更新 router_rule_bindings 状态 & 写入审计日志
    Svc-->>Web: 返回最新管控状态
```

### 3.2 临时放行（奖励时间）与到期自动恢复

```mermaid
sequenceDiagram
    actor Parent as 家长
    participant Svc as OverrideService
    participant DB as 数据库
    participant Sched as 倒计时调度器
    participant Router as 爱快 4.0 路由器

    Parent->>Svc: 一键“临时放行 30 分钟”
    Svc->>DB: 写入 temporary_overrides (type=allow, expires_at=now+30m)
    Svc->>Router: PATCH /security/mac-rules/{rid} {"enabled":"no"}
    Router-->>Svc: OK（设备立即恢复上网）
    Svc-->>Parent: 返回倒计时状态

    Note over Sched: 每 15 秒扫描到期任务
    Sched->>DB: 查询 status=active 且 expires_at <= now
    Sched->>Router: PATCH /security/mac-rules/{rid} {"enabled":"yes"}
    Router-->>Sched: OK（自动恢复原断网策略）
    Sched->>DB: 标记 override 为 expired & 记录系统审计日志
```

---

## 4. 核心数据模型设计（ER 图）

```mermaid
erDiagram
    users ||--o{ user_profile_scopes : "授权范围"
    users ||--o{ audit_logs : "操作记录"
    profiles ||--o{ user_profile_scopes : "被授权"
    profiles ||--o{ devices : "拥有设备"
    devices ||--o{ control_policies : "绑定策略"
    devices ||--o{ temporary_overrides : "临时覆盖"
    devices ||--o{ daily_usage_stats : "每日流量时长"
    time_schedules ||--o{ control_policies : "引用时间周期"
    control_policies ||--o{ router_rule_bindings : "映射爱快规则"
    routers ||--o{ router_rule_bindings : "所属路由器"

    users {
        bigint id PK
        string username UK
        string password_hash
        string role "super_admin|parent|viewer"
        bool enabled
        datetime last_login_at
    }

    routers {
        bigint id PK
        string name
        string base_url
        string encrypted_token
        bool is_default
        string status "online|offline|auth_error"
    }

    profiles {
        bigint id PK
        string name "如: 小明"
        string avatar
        string note
    }

    devices {
        bigint id PK
        bigint router_id FK
        bigint profile_id FK "可空"
        string mac UK
        string alias
        string hostname
        string last_ip
        string device_type "phone|tablet|pc|tv|other"
        bool is_protected "管理员防误锁标记"
        bool is_online
        datetime last_seen_at
    }

    time_schedules {
        bigint id PK
        string name
        string schedule_type "weekly|date"
        string weekdays "如: 12345"
        string start_time "HH:MM 或 YYYY-MM-DDTHH:MM"
        string end_time
        string ikuai_time_obj_name "对应爱快 time-objects 名称"
    }

    control_policies {
        bigint id PK
        bigint device_id FK
        bigint schedule_id FK "可空(全天生效)"
        string policy_type "block|qos|l7_block|url_block|quota"
        int upload_kbps "限速上传 Kbps"
        int download_kbps "限速下载 Kbps"
        int daily_quota_mb "每日流量配额"
        int daily_duration_min "每日时长配额"
        json extra_config "如 L7 app_proto / 域名列表"
        bool enabled
        int priority
    }

    temporary_overrides {
        bigint id PK
        bigint device_id FK
        string action "temp_allow|temp_block|temp_qos"
        int upload_kbps
        int download_kbps
        datetime expires_at
        string status "active|expired|cancelled"
        bigint created_by FK
    }

    router_rule_bindings {
        bigint id PK
        bigint router_id FK
        bigint policy_id FK
        string ikuai_resource "mac_rule|qos_mac|l7_rule|url_black|time_obj"
        string ikuai_rule_id "爱快返回的 rowid"
        string ikuai_tagname "ig_ 前缀唯一标识"
        string sync_status "synced|pending|failed|drifted"
        datetime last_synced_at
    }

    daily_usage_stats {
        bigint id PK
        bigint device_id FK
        date stat_date
        bigint total_up_bytes
        bigint total_down_bytes
        int active_minutes
    }

    audit_logs {
        bigint id PK
        bigint user_id FK
        string action
        string target_type
        string target_id
        json detail
        string status "success|failed"
        datetime created_at
    }
```

---

## 5. 关键安全与稳定性设计

### 5.1 认证与权限安全
- **密码存储**：使用 `Argon2id`（或 `bcrypt` cost=12）加盐哈希。
- **Token 机制**：短期 Access Token（30 分钟）+ 长期 HttpOnly Refresh Token（7 天，支持服务端吊销）。
- **爱快凭据保护**：爱快 API Bearer Token 使用 `AES-256-GCM` 加密后存入数据库，密钥通过环境变量 `IG_SECRET_KEY` 注入（未提供时首次启动自动生成持久化密钥文件），前端永不明文回显。
- **防误锁机制**：自动识别当前请求来源 IP 对应的设备，并允许标记 `is_protected=true`（如家长手机、NAS、管理 PC），阻止对其进行断网或极低限速操作。

### 5.2 爱快 MAC 控制模式冲突防护
爱快 `/api/v4.0/security/mac-mode` 决定了全局 MAC 控制是 **黑名单模式（`acl_mac=0`）** 还是 **白名单模式（`acl_mac=1`）**：
- 默认家长控制依赖 **黑名单模式（`acl_mac=0`）**（命中的 MAC 规则即禁止上网）。
- 系统在连接初始化及每次下发断网规则前，自动检查 `GET /api/v4.0/security/mac-mode`；若检测到路由器当前为白名单模式（`acl_mac=1`），立即在前端给出强提示，绝不静默篡改用户全局模式，避免导致全家断网。

### 5.3 部署架构与 CI/CD 交付
支持两种主流自托管方式，并以 **GHCR + Docker Compose** 作为标准交付链路：
1. **Docker Compose + GHCR（推荐）**：
   - 推送代码至 GitHub `main` 分支或发布 `v*.*.*` Tag 时，GitHub Actions（`.github/workflows/docker-publish.yml`）自动通过 Buildx 构建 `linux/amd64` 与 `linux/arm64` 多架构镜像并推送至 `ghcr.io/<owner>/ikuai-guardian`。
   - 目标宿主机（NAS / 软路由旁路 / 树莓派）通过 `docker-compose.yml` 直接拉取 GHCR 镜像并挂载 `./data:/app/data` 持久化 SQLite 数据库；内置 `tzdata` 并默认配置 `TZ=Asia/Shanghai`，保障时间周期策略准点触发。
2. **原生二进制**：直接下载对应 OS/架构的单一可执行文件，配合 systemd / Windows 服务运行，零运行时依赖。
