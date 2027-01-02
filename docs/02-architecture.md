# 系统架构设计文档 — ikuai-guardian

## 1. 架构设计原则

1. **应用编排 + 路由器底层执行（App-Orchestrated, Router-Enforced）**：
   - 在爱快 4.0 路由器侧，为每条托管规则创建一条全天（`00:00-23:59`, `1234567`）MAC 访问控制规则（`/api/v4.0/security/mac-rules`）。
   - 由后端 `WatchRestEngine`（每 15 秒轮询 `clients-online` 与 `clients-traffic-summary`）统一计算中国法定节假日、跨午夜时间窗、设备级多规则聚合、1 分钟真实平均速率活跃判定、使用/暂停/强制休息状态机以及 Home Assistant 异步语音提醒。
2. **边沿触发下发 + 3 分钟存在性对账**：
   - **边沿触发（Edge-Triggered）**：仅当规则计算出的期望通断状态相对上次本系统下发状态发生变化（或服务启动首次对齐）时，才向爱快下发 `PATCH /security/mac-rules/{id}`；同一状态持续期间，若用户在爱快原生后台临时手动开关该规则，本系统尊重该手动操作，绝不强行覆盖纠偏。
   - **存在性自愈对账**：每 3 分钟拉取一次爱快真实 MAC 规则列表（`GET /security/mac-rules`），校验规则是否真实存在于路由器上（规避爱快对不存在的 `rowid` 静默返回 `code=0` 的固件特性），若规则缺失则自动重建并更新 `rowid`。
3. **规则隔离与严格逆向清理（铁律）**：
   - 所有托管规则统一使用短命名 `ig_<mac后6位>_<policy_id>`（或手动断网规则 `ig_<mac后6位>_m`，均严格 ≤ 15 字符以符合爱快 `tagname` 长度限制），备注统一为 `ig_managed_p<id>` / `ig_manual_d<id>`（规避爱快 `2005` 非法字符限制）。
   - 删除路由器、设备或规则时，先逆向删除爱快远端对应规则并按 `ig_` 前缀扫尾，远端失败默认中止并返回 HTTP 502（仅显式携带 `?force=true` 允许仅删本地）。
4. **最高优先级手动覆盖与设备级多规则协同**：
   - 若设备 `manual_mode` 为 `allow` 或 `block`，引擎跳过该设备全部规则执行；点击「禁止上网」时优先复用该设备已有的爱快 MAC 规则，避免同 MAC 规则冲突。
   - 处于 `auto` 模式时，同一设备多条规则按设备级协同聚合：任意 `block` 命中或任意规则处于 `resting` 则断网；否则若存在 `allow` 规则，命中任意一条即放行。

---

## 2. 整体系统架构图

```mermaid
flowchart TB
    subgraph Client["客户端层（桌面管理台 / 手机浏览器）"]
        UI["React 19 + TypeScript SPA\n(Tailwind CSS v4 / 浅色·深色·跟随系统)"]
    end

    subgraph Backend["ikuai-guardian 后端服务（Go 1.23+ / Gin / 默认 :18680）"]
        API["HTTP API & 静态资源托管\n(/api/v1/* + embed.FS SPA)"]
        MW["中间件层\n(JWT 认证 / RBAC 角色鉴权)"]

        subgraph Handlers["业务控制器层 (handler)"]
            SetupAuth["Setup & Auth\n(初始化 / 30天记住密码)"]
            RouterH["RouterHandler\n(多路由 CRUD / 连通与MAC模式检测)"]
            DeviceH["DeviceHandler\n(终端发现 / 受控设备 / 总开关 / 手动允许禁止)"]
            PolicyH["PolicyHandler\n(四段式规则 CRUD / 同步 / 计时重置)"]
            HolidayH["HolidayHandler\n(节假日查询 / 手动覆盖 / 触发同步)"]
            ActivityH["ActivityHandler\n(设备·规则·全局动态 / CSV导出 / 清理)"]
            VersionH["VersionHandler\n(GitHub Releases/Tags 新版本检测 6h缓存)"]
            HAH["HomeAssistantHandler\n(HA接入配置 / 连通测试 / 音箱发现 / 试播)"]
        end

        subgraph Engine["后台调度引擎 (scheduler)"]
            WatchEngine["WatchRestEngine (每15秒)\n1m真实均速 / 跨午夜节假日 / 设备级聚合 / 边沿触发 / 3m存在性对账 / HA语音通知"]
            HolidaySync["HolidaySyncer (启动+每日)\nholiday-cn 多CDN同步 -> OnHolidaysChanged"]
        end

        Crypto["AES-256-GCM 凭据加密 (crypto)"]
        SDK["爱快 4.0 SDK 适配层 (ikuai)\nKeep-Alive(10s) / EOF自动重试 / nil清洗 / ig_扫尾"]
        HAClient["Home Assistant REST 客户端 (homeassistant)\n音箱发现 / 离线预检 / tts·notify·text·xiaomi_miot"]
        DB[("SQLite (WAL)\n./data/ikuai-guardian.db")]
        SecretFile[("持久化密钥\n./data/.jwt_secret")]
    end

    subgraph External["外部与局域网依赖"]
        IKAPI["爱快 4.0 路由器 (/api/v4.0)\nclients-online / traffic-summary / mac-mode / mac-rules"]
        HAAPI["Home Assistant (/api)\nstates / services / tts·notify·text"]
        CDN["中国节假日数据源\nholiday-cn (多CDN冗余)"]
        GH["GitHub API\nReleases / Tags 版本检测"]
    end

    UI -->|HTTP/HTTPS JSON| API
    API --> MW --> Handlers
    Handlers --> Crypto
    Handlers --> DB
    Handlers --> SDK
    Handlers --> HAClient
    Engine --> Crypto
    Engine --> DB
    Engine --> SDK
    Engine -->|异步非阻塞| HAClient
    HolidaySync -->|HTTPS| CDN
    HolidaySync -->|热重算| WatchEngine
    VersionH -->|HTTPS| GH
    SDK -->|HTTPS Bearer Token| IKAPI
    HAClient -->|HTTP/HTTPS Bearer Token| HAAPI
    Backend -.-> SecretFile
```

---

## 3. 核心状态机与跨午夜判定

### 3.1 使用-暂停-强制休息状态机（WatchRestEngine）

```mermaid
stateDiagram-v2
    [*] --> idle: 初始化
    idle --> blocked_window: 进入非允许日期/时段
    blocked_window --> idle: 进入允许窗口(放行)

    idle --> watching: 过去1分钟真实均速 >= 阈值
    watching --> watching: 持续累加使用时长(1分钟累计流量差值均速)
    watching --> paused: 1分钟均速跌破阈值(立即保留已用时长)
    paused --> watching: 离线 < 休息时长再活跃(继续累加)
    paused --> idle: 离线 >= 休息时长(使用时长清零)

    watching --> resting: 累计使用 >= 单次上限(自动断网)
    resting --> resting: 强制休息倒计时中(按绝对时间rest_until)
    resting --> idle: 休息时长届满(自动恢复并清零)

    watching --> blocked_window: 离开允许窗口(自动断网并清零)
    paused --> blocked_window: 离开允许窗口(自动断网并清零)
    resting --> blocked_window: 离开允许窗口(保持断网)
```

### 3.2 服务重启、稳态写库节流与离线时长准确性保障
- **状态持久化与稳态写库节流**：状态/计时/流量有任何变化立即持久化至 SQLite；若处于纯稳态（如夜间 `blocked_window` 或长时间 `idle` 无任何变化），改为每 **5 分钟**落盘一次心跳，显著降低软路由/NAS/SD 卡写入磨损；
- **强制休息期**：基于绝对时间戳 `rest_until` 判断，服务关闭 20 分钟后重启，首轮 Tick 1 秒内即可识别已休满并自动向爱快下发恢复放行；
- **离线清零期**：离线/待机期间按真实经过时间 `now - last_tick_at` 累加（不截断为 120s），停服期间的离线时长同样精准计入；
- **活跃使用期**：单次重启补算上限 120s，避免长时间停服误算使用时长。

### 3.3 Home Assistant 异步语音通知与离线校验机制
- **4 类通知时机与精准去重**：
  - `notify.before_block`（即将断网前 N 分钟）：覆盖计时循环剩余可用时长 `<= N` 分钟（按单次循环周期去重，进入休息或清零后重置）以及允许时段即将结束/禁止时段即将开始（按目标时间点去重）；
  - `notify.on_block`（已断网/进入强制休息）：仅在真实由放行跃迁至 `resting` / `blocked_window` 时触发；
  - `notify.before_unblock`（即将解除断网前 N 分钟）：覆盖 `resting` 的 `RestUntil` 倒计时与 `blocked_window` 的下一次允许时段起点倒计时（按目标时间点去重）；
  - `notify.on_unblock`（已解除断网/恢复上网）：仅在真实由 `resting` / `blocked_window` 跃迁回放行时触发。
- **播报前在线预检**：调用 `/api/states/{entity_id}` 校验音箱状态——`unavailable` 统一判定为离线并返回 `ErrSpeakerOffline`；`media_player.*` 的 `unknown`/空状态亦判定为离线，而 `notify.*` / `text.*` 仅 `unavailable` 视为离线（兼容 HA `NotifyEntity` 首次未触发前状态为 `unknown` 的原生行为）。
- **异步隔离与审计落库**：每次语音播报在独立 Goroutine 中执行（10 秒超时），绝不阻塞 15 秒主调度循环与爱快规则下发；无论成功、音箱离线或网络失败，均向 `audit_logs` 写入 `category=execution` 完整记录。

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
        string device_type "phone|tablet|pc|tv|game|other"
        bool enabled "设备总开关"
        string manual_mode "auto|allow|block(最高优先级)"
        string manual_ikuai_rule_id "无策略时手动断网规则 rowid"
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
        int64 last_traffic_bps "1分钟真实均速 B/s"
        datetime last_tick_at
    }

    home_assistant_configs {
        uint id PK "单例(ID=1)"
        bool enabled
        string base_url
        string token "AES-256-GCM 密文(enc:v1:...)"
        string default_tts_entity
        string status "online|offline|unknown"
        datetime last_checked_at
        string last_error
    }

    holiday_overrides {
        uint id PK
        string date UK "YYYY-MM-DD"
        string day_type "holiday|workday"
        string note
        string source "auto|manual"
    }

    audit_logs {
        uint id PK
        string category "operation|execution"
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

## 5. 安全、平滑升级与交付架构

- **凭据加密与密钥持久化**：未配置 `IG_SECRET_KEY` 时自动在 `./data/.jwt_secret` 生成并持久化 32 字节随机密钥；路由器 Token 与 Home Assistant 长期访问令牌均采用 `AES-256-GCM`（`enc:v1:` 前缀）加密存储。
- **零人工迁移的向后兼容升级设计**：
  - **新增功能表**：通过 GORM `AutoMigrate` 自动执行非破坏性建表（如新增 `home_assistant_configs`），不影响旧表已有数据；
  - **规则配置演进**：规则扩展能力（如日期多选、计时循环、Home Assistant 多音箱 `notification.speakers`）统一沉淀在 `control_policies.extra_config` JSON 中，代码层对缺失字段做显式兼容（如 `ResolveSpeakers()` 兼容历史单选 `entity_id`、`*bool` 字段 `nil` 默认兼容 `true`），确保旧版 SQLite 数据库直接升级零报错、零数据丢失。
- **Docker 权限自适应**：容器通过 `su-exec` 入口脚本在启动时自动 `chown -R guardian:guardian /app/data` 并降权运行（若宿主机文件系统不支持 `chown` 则平滑降级以 root 运行），彻底消除 SQLite 挂载目录权限报错。
- **GHCR 镜像发布**：仅在推送不带 `v` 前缀的语义化版本标签（如 `0.2.0`）或手动触发 `workflow_dispatch` 时构建 `linux/amd64` + `linux/arm64` 多架构镜像。
