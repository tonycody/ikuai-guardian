# 系统架构设计文档 — ikuai-guardian

## 1. 架构设计原则

1. **应用编排 + 路由器底层执行（App-Orchestrated, Router-Enforced）**：
   - 在爱快 4.0 路由器侧，为每条托管规则创建一条极简的全天（`00:00-23:59`, `1234567`）MAC 控制规则（`/api/v4.0/security/mac-rules`）。
   - 由 `ikuai-guardian` 后端 `WatchRestEngine`（每 15 秒轮询）统一计算中国法定节假日、跨午夜时间窗、设备级多规则聚合以及动态观看/暂停/强制休息状态机，并通过幂等的 `PATCH /api/v4.0/security/mac-rules/{id}`（`enabled: "yes" | "no"`）精准驱动爱快内核态执行通断。
2. **规则隔离与严格逆向清理（铁律）**：
   - 所有托管规则统一使用短命名 `ig_<mac后6位>_<policy_id>`（严格 ≤ 15 字符以符合爱快 4.0 实机 `tagname` 长度限制），备注统一为 `ig_managed_p<id>`（规避爱快 `2005` 非法字符限制）。
   - **逆向对称原则**：
     - **删除路由器**：先按策略逐条删除爱快远端规则，再调用 `CleanupManagedRules` 按 `ig_` 前缀全量扫尾，最后级联删除本地设备、策略与状态；
     - **删除设备**：先逐条删除该设备爱快规则，再按 `ig_<mac后6位>_` 前缀扫尾，最后级联删除本地记录；
     - **删除规则**：先删除爱快对应规则，再删本地记录；
     - **失败拦截保护**：远端清理失败默认中止删除并报错（HTTP 502），仅在用户二次确认携带 `?force=true` 时才允许仅删本地记录。
3. **设备级多规则协同聚合**：
   - 同一台设备上可能同时存在多条规则（例如：工作日允许时段 + 节假日允许时段 + 特定日期禁网时段）。
   - 调度引擎在每个 Tick 内按 `router_id -> device_id` 分组聚合计算：
     1. 只要命中任意一条 `block`（禁止上网）规则 → 窗口判定为禁止；
     2. 否则若该设备存在 `allow`（允许上网）规则，命中任意一条 `allow` 规则即放行，全部未命中则禁止；
     3. 在窗口放行状态下，仅对当前命中的规则推进计时循环状态机；若任意一条规则处于 `resting`（强制休息），设备整体断网；
     4. 最终得出设备唯一的 `finalDeviceBlock` 决议，统一同步到该设备下的爱快规则，杜绝多条规则在同一设备上互相打架。
4. **单机轻量化与可移植性**：
   - 前端静态资源通过 Go `embed.FS` 内嵌进后端二进制，配合纯 Go SQLite（`glebarez/sqlite`，WAL 模式）实现零 CGO、单容器/单文件即开即用。

---

## 2. 整体系统架构图

```mermaid
flowchart TB
    subgraph Client["客户端层（桌面管理台 / 手机浏览器）"]
        UI["React 19 + TypeScript SPA\n(Tailwind CSS v4 / 浅色·深色·跟随系统)"]
    end

    subgraph Backend["ikuai-guardian 后端服务（Go 1.23+ / Gin）"]
        API["HTTP API & 静态资源托管\n(/api/v1/* + embed.FS SPA)"]
        MW["中间件层\n(JWT 认证 / RBAC 角色鉴权)"]

        subgraph Handlers["业务控制器层 (handler)"]
            SetupAuth["Setup & Auth\n(初始化 / 30天记住密码)"]
            RouterH["RouterHandler\n(多路由 CRUD / 连通与MAC模式检测)"]
            DeviceH["DeviceHandler\n(终端发现 / 受控设备 / 启停总开关)"]
            PolicyH["PolicyHandler\n(四段式规则 CRUD / 同步)"]
            HolidayH["HolidayHandler\n(节假日查询 / 手动覆盖 / 触发同步)"]
            ActivityH["ActivityHandler\n(执行动态 / 操作审计 / CSV导出 / 清理)"]
        end

        subgraph Engine["后台调度引擎 (scheduler)"]
            WatchEngine["WatchRestEngine (每15秒)\n跨午夜节假日 / 设备级聚合 / 观看休息状态机"]
            HolidaySync["HolidaySyncer (启动+每日)\nholiday-cn 多CDN同步 -> OnHolidaysChanged"]
        end

        Crypto["AES-256-GCM 凭据加密 (crypto)"]
        SDK["爱快 4.0 SDK 适配层 (ikuai)\nBearer Auth / nil清洗 / MAC规则CRUD / ig_扫尾"]
        DB[("SQLite (WAL)\n./data/ikuai-guardian.db")]
        SecretFile[("持久化密钥\n./data/.jwt_secret")]
    end

    subgraph External["外部与局域网依赖"]
        IKAPI["爱快 4.0 路由器 (/api/v4.0)\nclients-online/offline / mac-mode / mac-rules"]
        CDN["中国节假日数据源\nholiday-cn (多CDN冗余)"]
    end

    UI -->|HTTP/HTTPS JSON| API
    API --> MW --> Handlers
    Handlers --> Crypto
    Handlers --> DB
    Handlers --> SDK
    Engine --> Crypto
    Engine --> DB
    Engine --> SDK
    HolidaySync -->|HTTPS| CDN
    HolidaySync -->|热重算| WatchEngine
    SDK -->|HTTPS Bearer Token| IKAPI
    Backend -.-> SecretFile
```

---

## 3. 核心状态机与执行时序

### 3.1 观看-暂停-强制休息状态机（WatchRestEngine）

```mermaid
stateDiagram-v2
    [*] --> idle: 初始化
    idle --> blocked_window: 进入非允许日期/时段
    blocked_window --> idle: 进入允许窗口(放行)

    idle --> watching: 检测到在线且流量 >= 阈值
    watching --> watching: 持续累加观看时长
    watching --> paused: 设备关机或低于阈值(保留已看时长)
    paused --> watching: 暂停 < 休息时长再开(继续累加)
    paused --> idle: 暂停 >= 休息时长(观看时长清零)

    watching --> resting: 累计观看 >= 单次上限(自动断网)
    resting --> resting: 强制休息倒计时中(保持断网)
    resting --> idle: 休息时长届满(自动恢复并清零)

    watching --> blocked_window: 离开允许窗口(自动断网并清零)
    paused --> blocked_window: 离开允许窗口(自动断网并清零)
    resting --> blocked_window: 离开允许窗口(保持断网)
```

### 3.2 跨午夜时段节假日判定规则
当规则配置跨午夜时段（如工作日 `22:00 ~ 07:00` 禁止上网）：
- 当日 `22:00 ~ 23:59`：按 **当天** 的工作日/节假日/自定义日期区间判定；
- 次日 `00:00 ~ 07:00`：按 **前一天（yesterday）** 的工作日/节假日/自定义日期区间判定（例如周五晚 22:00 开始的宵禁，在周六凌晨 02:00 依然按周五工作日属性继续生效）。

---

## 4. 核心数据模型（ER 图）

```mermaid
erDiagram
    routers ||--o{ devices : "纳管设备"
    routers ||--o{ control_policies : "所属路由"
    devices ||--o{ control_policies : "绑定规则"
    control_policies ||--o| watch_rest_states : "运行态"
    users ||--o{ audit_logs : "操作记录"

    users {
        uint id PK
        string username UK
        string password_hash
        string role "super_admin|parent|viewer"
        bool enabled
        datetime last_login_at
    }

    routers {
        uint id PK
        string name
        string base_url
        string token "AES-256-GCM 密文(enc:v1:...)"
        bool is_default
        string status "online|offline|unknown"
    }

    devices {
        uint id PK
        uint router_id FK "与 mac 组成复合唯一索引"
        string mac "大写标准 MAC"
        string alias
        string hostname
        string last_ip
        string device_type "phone|tablet|pc|tv|other"
        bool enabled "设备总开关"
        bool is_protected
        bool is_online
        datetime last_seen_at
    }

    control_policies {
        uint id PK
        uint router_id FK
        uint device_id FK
        string name
        string policy_type "watch_rest(统一规则模型)"
        string ikuai_rule_id "爱快 rowid"
        string ikuai_tag_name "ig_<mac后6位>_<id>"
        string sync_status "synced|pending|failed"
        string sync_error
        string extra_config "WatchRestConfig JSON"
        bool enabled
    }

    watch_rest_states {
        uint id PK
        uint policy_id UK
        uint device_id
        string state "idle|watching|paused|resting|blocked_window"
        int accumulated_watch_sec
        int accumulated_idle_sec
        datetime rest_until
        bool last_active
        int64 last_traffic_bps
        datetime last_tick_at
    }

    holiday_overrides {
        uint id PK
        string date UK "YYYY-MM-DD"
        string day_type "holiday|workday"
        string name
        string source "auto|manual"
    }

    audit_logs {
        uint id PK
        string category "operation|execution|auth"
        uint user_id
        string username
        uint router_id
        uint device_id
        string device_name
        string action
        string target_type
        string target_id
        string detail
        datetime next_trigger_at
        string next_trigger_desc
        string client_ip
        string status "success|failed|synced"
        datetime created_at
    }
```

---

## 5. 安全与交付架构

### 5.1 认证、密钥与加密
- **密码哈希**：`bcrypt` 加盐存储。
- **持久化签名密钥**：优先读取 `IG_SECRET_KEY`；未配置时首次启动自动生成 32 字节随机十六进制密钥并写入 `./data/.jwt_secret`（权限 `0600`），重启不失效。
- **路由器 Token 静态加密**：使用基于 `SecretKey`（SHA-256 派生 32 字节密钥）的 `AES-256-GCM` 算法加密存储，密文带 `enc:v1:` 前缀，解密时自动向后兼容旧版明文记录，前端永不返回明文 Token。
- **MAC 模式安全防护**：测试路由器连通性时同时查询 `/security/mac-mode`，若路由器为白名单模式（`acl_mac=1`），前端给出显式告警而不静默修改路由器全局配置。

### 5.2 部署与 CI/CD
- **GHCR 镜像发布**：`.github/workflows/docker-publish.yml` 仅在推送 **不带 `v` 前缀的语义化版本标签**（如 `0.1.0`、`1.0.0`）或手动触发 `workflow_dispatch` 时构建 `linux/amd64` 与 `linux/arm64` 多架构镜像并推送至 `ghcr.io/<owner>/ikuai-guardian`，日常开发推送 `main` 分支不会产生垃圾镜像版本。
- **Docker Compose 部署**：通过根目录 `docker-compose.yml` 挂载 `./data:/app/data`，内置 `tzdata` 默认 `TZ=Asia/Shanghai`，保障本地时间与节假日判断准确。
