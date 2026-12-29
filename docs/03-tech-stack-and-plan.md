# 技术选型与详细技术方案 — ikuai-guardian

## 1. 技术选型决策与对比

### 1.1 后端语言与框架选型：**Go 1.23+ (`Gin` + `GORM`)**

| 候选方案 | 优点 | 缺点 | 结论 |
| --- | --- | --- | --- |
| **Go (Gin + GORM)** | 与爱快官方 `ikuai-cli` 同源语言；单二进制免依赖；内存占用低（20~40MB）；原生并发适合轮询与定时调度；可直接 `embed` 前端静态资源 | 泛型和 ORM 生态略逊于 Java/TS | **选用（最佳匹配家庭软路由/NAS 场景）** |
| Node.js / TypeScript (NestJS) | 与前端同语言、类型共享方便 | 内存占用较高（150MB+），打包单二进制不如 Go 轻量 | 备选 |
| Python (FastAPI) | 开发极快、脚本化能力强 | 部署依赖虚拟环境/镜像较大，多任务并发调度不如 Go 轻巧 | 不选用 |

### 1.2 前端语言与框架选型：**TypeScript + React 19 + Vite + Tailwind CSS + shadcn/ui**
- **状态与数据请求**：`TanStack Query v5`（负责服务端缓存、在线设备列表定时轮询刷新、乐观更新） + `Zustand`（全局登录态、主题与侧边栏状态）。
- **表单与校验**：`React Hook Form` + `Zod`（强类型校验 MAC 地址、限速值、时间区间）。
- **数据可视化**：`Recharts`（轻量、响应式，用于设备流量趋势、应用协议饼图/柱状图）。
- **移动端适配**：Tailwind 响应式布局 + 底部移动端导航栏（支持手机主屏幕 PWA 快捷方式，方便家长随时一键断网/临时放行）。

### 1.3 数据库选型：**SQLite（默认） + PostgreSQL（可选）**
- 使用纯 Go SQLite 驱动 `modernc.org/sqlite`（无需 CGO，完美支持 Windows/Linux/ARM64 交叉编译）。
- 启动时自动开启 `PRAGMA journal_mode=WAL;`、`PRAGMA busy_timeout=5000;`、`PRAGMA foreign_keys=ON;`。
- 通过 GORM 统一封装数据访问层，配置 `IG_DB_DSN` 即可无缝切换 PostgreSQL。

---

## 2. 爱快 4.0 SDK 适配层设计（`backend/internal/ikuai`）

通过深入分析 `ikuai-cli` 源码，爱快 4.0 本地 REST API 存在若干必须由 SDK 统一屏蔽的底层细节：

### 2.1 统一协议与容错处理
1. **基础路径与认证**：统一前缀 `/api/v4.0`，请求头携带 `Authorization: Bearer <token>`、`Content-Type: application/json`。
2. **自签名 TLS 证书**：爱快路由器本地管理口默认使用自签名 HTTPS 证书，HTTP Client 默认配置 `InsecureSkipVerify: true`（同时支持通过配置开启自定义 CA 校验证书）。
3. **固件 `nil` 非法 JSON 清洗**：部分爱快 4.0 固件版本会在 JSON 响应中输出裸 `nil`（非标准 `null`）。SDK 需在 `json.Unmarshal` 之前实现状态机式清洗器（跳过字符串引号内部，仅将值位置的裸 `nil` 替换为 `null`，参考 `ikuai-cli/internal/api/client.go` 的 `sanitizeNil`）。
4. **响应信封归一化**：
   - 成功判定：`HTTP 2xx` 且 `code == 0 || code == 20000`。
   - 负载提取：优先读取 `data`，其次读取 `results`（监控类接口如 `/monitoring/cpu` 使用 `results`），创建接口返回顶层 `rowid`（兼容数字和字符串两种类型）。
   - 常见错误码映射：
     - `3001`：参数校验错误（解析 `details` 字段精确提示）；
     - `3007` / `1008`：Token 无效或会话过期（触发路由器状态置为 `auth_error` 并告警）。

### 2.2 全量 PUT 合并更新策略（Read-Modify-Write）
爱快 4.0 绝大多数资源的 `PUT /api/v4.0/{resource}/{id}` 要求提交**完整字段体**（缺失字段会被重置或报错），而 `PATCH` 仅用于切换 `enabled`（`"yes"`/`"no"`）。
因此 SDK 统一封装 `UpdateWithMerge` 模式：
1. 先 `GET /api/v4.0/{resource}/{id}` 获取当前完整对象；
2. 剔除只读字段（如 `id`），并将空对象 `{}` 类型的 `custom`/`object` 规范化为空数组 `[]`（避免爱快序列化空数组为 `{}` 导致的校验失败）；
3. 合并本次变更字段后执行 `PUT`。

### 2.3 地址/时间嵌套结构构造器
爱快 4.0 的 QoS、ACL、L7、MAC 规则广泛使用统一的嵌套对象格式：
```json
{
  "custom": ["AA:BB:CC:DD:EE:FF"],
  "object": []
}
```
时间字段 `time` 的标准结构：
```json
{
  "custom": [
    {
      "type": "weekly",
      "weekdays": "12345",
      "start_time": "22:00",
      "end_time": "23:59",
      "comment": "ig_managed"
    }
  ],
  "object": []
}
```
SDK 提供强类型结构体 `NestedField` 与 `TimeField` 及辅助构造器，彻底避免手拼 JSON 出错。

---

## 3. 核心业务模块技术方案

### 3.1 跨午夜时间段自动拆分算法
用户在前端配置一条“每周一至周五 22:00 到次日 07:00 断网”的规则时，爱快单条时间段要求 `start_time < end_time`。
策略编译器（Policy Compiler）自动处理：
- 若 `start_time <= end_time`：直接生成 1 条规则片段。
- 若 `start_time > end_time`（跨午夜）：
  1. 当日片段：`weekdays` 不变，`start_time` ~ `23:59`；
  2. 次日片段：`weekdays` 整体循环右移 1 天（如 `12345` -> `23456`，`7` -> `1`），`00:00` ~ `end_time`。

### 3.2 爱快规则命名规范与防污染机制
所有由 `ikuai-guardian` 创建的爱快规则均遵守统一命名规范：
- 时间对象：`ig_t_{schedule_id}`
- MAC 断网规则：`ig_blk_{mac_compact}_{policy_id}`
- MAC 限速规则：`ig_qos_{mac_compact}_{policy_id}`
- L7 应用拦截：`ig_l7_{mac_compact}_{policy_id}`
- URL 黑名单：`ig_url_{mac_compact}_{policy_id}`
- `comment` 字段统一携带元数据标记：`[ikuai-guardian] device=<alias> policy=<id>`

**规则对账器（Reconciler）逻辑**：
- 定期（默认每 5 分钟）拉取爱快上以 `ig_` 开头的规则列表，与本地 `router_rule_bindings` 表比对：
  - 本地存在但路由器缺失 -> 标记 `drifted`，支持自动重建或人工一键修复；
  - 路由器存在多余的 `ig_` 孤儿规则 -> 自动清理；
  - 非 `ig_` 规则 -> **完全只读忽略，绝不触碰**。

### 3.3 后台调度任务清单（`robfig/cron`）

| 任务名称 | 执行频率 | 职责 |
| --- | --- | --- |
| `DeviceSyncJob` | 每 30 秒 | 拉取 `/monitoring/clients-online` 与 `clients-offline`，更新设备在线状态、IP、实时速率与 `last_seen_at` |
| `OverrideExpiryJob` | 每 15 秒 | 扫描已到期的 `temporary_overrides`，自动恢复原规则（`PATCH enabled`）并更新状态 |
| `QuotaMonitorJob` | 每 1 分钟 | 采集在线受控设备的累计流量（`/monitoring/clients-traffic-summary`）与活跃分钟数，超额自动触发断网或降速 |
| `QuotaDailyResetJob` | 每日 00:00:05 | 重置因昨日配额超限被触发的临时限制规则，开启新一天统计 |
| `RuleReconcileJob` | 每 5 分钟 | 检测路由器连通性、MAC 模式及 `ig_` 规则漂移状态 |

---

## 4. 后端 REST API 规划（`/api/v1`）

| 模块 | 方法与路径 | 说明 | 最低权限 |
| --- | --- | --- | --- |
| **认证** | `POST /api/v1/auth/login` | 用户登录，签发 JWT + Refresh Cookie | 公开 |
| | `POST /api/v1/auth/refresh` | 刷新 Access Token | 登录态 |
| | `POST /api/v1/auth/logout` | 注销登录 | 登录态 |
| | `GET /api/v1/auth/me` | 获取当前用户信息与权限 | 登录态 |
| **系统初始化** | `GET /api/v1/setup/status` | 检查是否已完成首次初始化 | 公开 |
| | `POST /api/v1/setup/init` | 初始化超管账号与默认爱快路由器 | 仅未初始化时 |
| **用户管理** | `GET/POST /api/v1/admin/users` | 后台用户列表与创建 | `super_admin` |
| | `PUT/DELETE /api/v1/admin/users/:id` | 修改角色/范围/密码、删除用户 | `super_admin` |
| **路由器管理** | `GET/PUT /api/v1/admin/routers/:id` | 查看/更新爱快地址与 Token | `super_admin` |
| | `POST /api/v1/admin/routers/:id/test` | 测试爱快 API 连通性与 MAC 模式 | `super_admin` |
| **设备与成员** | `GET /api/v1/devices` | 获取设备列表（支持在线/受控筛选） | `viewer` |
| | `POST /api/v1/devices/sync` | 立即触发从爱快同步设备 | `parent` |
| | `PUT /api/v1/devices/:id` | 更新设备备注、类型、所属成员、防误锁 | `parent` |
| | `GET /api/v1/devices/:id/insights` | 获取单设备实时速率、应用协议与流量趋势 | `viewer` |
| | `GET/POST/PUT/DELETE /api/v1/profiles` | 家庭成员 CRUD 及批量管控 | `parent` |
| **控制与策略** | `POST /api/v1/devices/:id/block` | 一键断网 / 恢复上网 | `parent` |
| | `POST /api/v1/devices/:id/qos` | 快捷设置/取消设备上下行限速 | `parent` |
| | `POST /api/v1/devices/:id/override` | 创建临时放行或临时断网（指定分钟数） | `parent` |
| | `DELETE /api/v1/devices/:id/override` | 提前结束当前临时覆盖 | `parent` |
| | `GET/POST/PUT/DELETE /api/v1/schedules` | 时间周期模板 CRUD | `parent` |
| | `GET/POST/PUT/DELETE /api/v1/policies` | 设备周期策略 CRUD（自动下发爱快） | `parent` |
| **对账与审计** | `POST /api/v1/reconcile` | 手动触发爱快规则状态对账与修复 | `parent` |
| | `GET /api/v1/audit-logs` | 分页查询操作审计日志 | `super_admin` |

---

## 5. 工程规范与测试策略

1. **后端测试**：
   - 使用 Go `httptest.Server` 编写爱快 4.0 Mock Server，覆盖 `nil` JSON 清洗、Token 过期错误码、全量 PUT 合并、跨午夜时间拆分与规则 Diff 逻辑的单元测试。
2. **配置管理**：
   - 全部运行配置支持环境变量覆盖（`IG_ADDR`、`IG_DB_PATH`、`IG_SECRET_KEY`、`IG_LOG_LEVEL`），提供 `.env.example`。
3. **构建与 CI/CD 发布（GHCR + Docker Compose）**：
   - 根目录提供多阶段 `Dockerfile`（Go 静态编译 `CGO_ENABLED=0` + `alpine:3.21` 运行时，含 `ca-certificates` 与 `tzdata`；Phase 2 接入前端后启用 `frontend-builder` 阶段将静态产物通过 `embed.FS` 内嵌进后端二进制）。
   - 配置 GitHub Actions（`.github/workflows/docker-publish.yml`），使用 `GITHUB_TOKEN` 自动登录 `ghcr.io`，通过 `docker/build-push-action` + `type=gha` 缓存自动构建并推送 `linux/amd64` 和 `linux/arm64` 双架构镜像。
   - 根目录提供生产级 `docker-compose.yml`（默认拉取 GHCR 镜像）及 `deploy/docker-compose.local.yml`（本地构建覆盖配置）。
