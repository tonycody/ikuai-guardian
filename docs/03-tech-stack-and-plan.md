# 技术选型与详细技术方案 — ikuai-guardian

## 1. 技术选型与工程架构

### 1.1 后端：**Go 1.23+ (`Gin` + `GORM` + `glebarez/sqlite`)**
- **为什么选择 Go**：与爱快官方 `ikuai-cli` 同源；单二进制部署、常驻内存 ~25-40MB；原生 goroutine 非常适合 15 秒轮询调度与多路由器并发访问；可直接通过 `embed.FS` 内嵌前端静态产物。
- **数据库驱动**：选用纯 Go 实现的 `github.com/glebarez/sqlite`（底层 `modernc.org/sqlite`，零 CGO），在 Windows / Linux / ARM64 下均可轻松交叉编译；启动时自动开启 `WAL` 模式与 `busy_timeout=5000`。

### 1.2 前端：**TypeScript + React 19 + Vite + Tailwind CSS v4 + Lucide Icons**
- **响应式与主题**：基于 Tailwind CSS v4 与 `html.dark` 类名实现 **浅色 / 深色 / 跟随系统** 三态主题切换（状态持久化于 `localStorage`）。
- **静态内嵌**：`frontend/dist` 构建产物复制到 `backend/web/dist`，由 Go `embed.FS` 统一托管（含 SPA History Fallback），前后端共用同一端口（默认 `:8080`）。

---

## 2. 爱快 4.0 SDK 适配层设计（`backend/internal/ikuai`）

通过分析 `ikuaidev/ikuai-cli` 源码及实机测试，SDK 层统一屏蔽了爱快 4.0 本地 REST API 的底层细节：

1. **基础路径与认证**：统一请求 `<base_url>/api/v4.0/...`，携带 `Authorization: Bearer <token>`；支持路由器自签名 HTTPS 证书（`InsecureSkipVerify: true`）。
2. **固件 `nil` 非法 JSON 清洗**：在 `json.Unmarshal` 前通过状态机 `sanitizeNil` 跳过引号内字符串，仅将值位置的裸 `nil` 替换为标准 `null`。
3. **响应信封归一化**：
   - 兼容 `code == 0` 与 `code == 20000` 为成功；
   - 兼容顶层 `rowid` 为整数或字符串；
   - 解析错误详情 `details`（如 `3001` 参数校验错误、`2005` 非法字符错误）。
4. **实机验证的规则命名与字段约束**：
   - `tagname`：实机存在严格长度限制（超过约 16 字符触发 `3001: 参数错误: tagname`），因此统一规范为 **`ig_<mac后6位>_<policyID>`**（例如 `ig_391021_3`，长度 ≤ 15 字符）。
   - `comment`：实机禁止包含 `[`、`]`、`=` 以及空格（否则触发 `2005: Invalid characters`），因此统一规范为 **`ig_managed_p<policyID>`**（仅字母数字下划线）。
5. **对称逆向清理（`CleanupManagedRules`）**：
   - 通过 `GET /security/mac-rules`（以及历史兼容的 `/network/qos/mac`）枚举路由器上所有规则，严格按 `strings.HasPrefix(tagname, "ig_")` 过滤并删除匹配目标，绝不触碰任何非 `ig_` 用户规则。

---

## 3. 核心调度与业务实现

### 3.1 后台调度引擎（`backend/internal/scheduler`）

| 组件 | 触发机制 | 核心职责 |
| --- | --- | --- |
| **`WatchRestEngine`** | 每 15 秒 Tick + 策略/设备/节假日变更立即触发 | 按路由器批量拉取在线终端流量 → 按设备聚合全部启用规则 → 计算跨午夜日期与时段窗口 → 推进观看/暂停/强制休息状态机 → 幂等下发 `PATCH /security/mac-rules/{id}` → 状态切换时写入 `execution` 执行动态与下次触发时间 |
| **`HolidaySyncer`** | 启动后立即执行 + 每 24 小时定时执行 + 手动接口触发 | 从 `holiday-cn` 多 CDN 源（jsdelivr / fastly / github raw）拉取当年与次年法定节假日及调休清单，写入 `source=auto` 记录（不覆盖 `source=manual`），完成后调用 `WatchRestEngine.OnHolidaysChanged()` 立即重算全部规则 |

### 3.2 四段式规则数据结构（`WatchRestConfig`）
存储在 `control_policies.extra_config`（JSON）：
```json
{
  "action_mode": "allow",
  "apply_workday": false,
  "apply_holiday": true,
  "apply_custom_range": false,
  "date_start": "",
  "date_end": "",
  "all_day": false,
  "start_time": "07:00",
  "end_time": "21:00",
  "cycle_enabled": true,
  "watch_limit_min": 40,
  "rest_duration_min": 15,
  "active_threshold_kbps": 50
}
```
- 支持向后兼容旧版 `date_scope` / `block_workdays` / `holiday_all_day` 字段（通过 `normalizeWatchRestConfig` 自动归一化）。

### 3.3 凭据加密与持久化密钥（`backend/internal/crypto` & `config`）
- `config.Load()`：优先读取 `IG_SECRET_KEY`，若为空则读取或自动生成 `<db_dir>/.jwt_secret`（32 字节随机 hex，权限 `0600`），确保容器重建/进程重启后登录态与加密密钥持续一致。
- `crypto.Encrypt` / `crypto.Decrypt`：使用 `SHA-256(SecretKey)` 派生 32 字节密钥执行 `AES-256-GCM` 加密，密文格式 `enc:v1:<base64(nonce+ciphertext)>`；解密时若不带 `enc:v1:` 前缀则按明文返回，平滑兼容历史数据。

---

## 4. 后端 REST API 清单（`/api/v1`）

| 模块 | 方法与路径 | 说明 | 权限 |
| --- | --- | --- | --- |
| **健康检查** | `GET /api/v1/health` | 返回服务状态与版本号（`0.1.0`） | 公开 |
| **系统初始化** | `GET /api/v1/setup/status` | 检查是否已完成首次初始化及默认用户名 | 公开 |
| | `POST /api/v1/setup/init` | 首次设定管理员密码（可同时添加初始路由） | 仅未初始化时 |
| **认证** | `POST /api/v1/auth/login` | 登录（支持 `remember_me` 签发 30 天 JWT） | 公开 |
| | `GET /api/v1/auth/me` | 获取当前登录用户信息 | 登录态 |
| | `POST /api/v1/auth/logout` | 退出登录并记录审计日志 | 登录态 |
| **概览** | `GET /api/v1/dashboard/summary` | 汇总路由器、受控设备、规则及状态统计 | 登录态 |
| **路由器管理** | `GET /api/v1/routers` | 获取已配置的爱快路由器列表（Token 脱敏） | 登录态 |
| | `POST /api/v1/routers` | 添加爱快路由器（Token AES-GCM 加密入库） | `super_admin` |
| | `PUT /api/v1/routers/:id` | 更新路由器地址、名称、Token 或默认标记 | `super_admin` |
| | `DELETE /api/v1/routers/:id` | 逆向清理爱快 `ig_` 规则并级联删除路由（支持 `?force=true`） | `super_admin` |
| | `POST /api/v1/routers/:id/default` | 设为默认路由器 | `super_admin` |
| | `POST /api/v1/routers/:id/test` | 测试爱快连通性并返回 `mac_mode` 供前端校验 | `super_admin` |
| | `GET /api/v1/routers/:id/discover-clients` | 从指定路由器拉取在线与离线终端列表 | 登录态 |
| **设备与规则** | `GET /api/v1/devices` | 获取受控设备列表（含关联规则与实时计时状态） | 登录态 |
| | `POST /api/v1/devices` | 从路由认领并创建受控设备 | `parent`+ |
| | `PUT /api/v1/devices/:id` | 编辑设备别名、类型或保护标记 | `parent`+ |
| | `PATCH /api/v1/devices/:id/toggle` | 切换设备总开关（停用时立即暂停全部爱快规则） | `parent`+ |
| | `DELETE /api/v1/devices/:id` | 逆向清理设备爱快规则并删除设备（支持 `?force=true`） | `parent`+ |
| | `POST /api/v1/devices/:id/policies` | 为设备创建四段式管控规则并同步至爱快 | `parent`+ |
| | `PUT /api/v1/devices/:id/policies/:policyId` | 修改已有规则配置并立即重算同步 | `parent`+ |
| | `PATCH /api/v1/devices/:id/policies/:policyId/toggle` | 单独启用/停用某条规则 | `parent`+ |
| | `DELETE /api/v1/devices/:id/policies/:policyId` | 逆向删除爱快规则并删除本地记录（支持 `?force=true`） | `parent`+ |
| **节假日管理** | `GET /api/v1/holidays` | 查询节假日与调休清单（支持 `?year=`） | 登录态 |
| | `POST /api/v1/holidays` | 新增/更新手动节假日覆盖（触发引擎热重算） | `parent`+ |
| | `DELETE /api/v1/holidays/:id` | 删除指定覆盖记录（触发引擎热重算） | `parent`+ |
| | `POST /api/v1/holidays/sync` | 手动触发从中国法定节假日数据源同步 | `parent`+ |
| **行为动态与审计** | `GET /api/v1/activities` | 分页与多条件查询执行动态与操作/登录审计 | 登录态 |
| | `GET /api/v1/activities/export` | 按当前筛选条件导出 UTF-8 CSV 审计日志 | 登录态 |
| | `DELETE /api/v1/activities/prune` | 清理指定天数（默认 30 天）前的历史日志 | `super_admin` |

---

## 5. 测试与 CI/CD 规范

1. **后端单元测试**：覆盖观看/暂停/清零/强制休息状态机、跨午夜前一天节假日判定、同设备多规则协同聚合、节假日覆盖、自定义日期区间等核心逻辑（`go test -v ./...`）。
2. **环境变量**：支持 `IG_ADDR`、`IG_DB_PATH`、`IG_SECRET_KEY`、`IG_DEFAULT_ADMIN_USER`、`IG_LOG_LEVEL`（见 `.env.example`）。
3. **发布流程**：
   - 版本号不带 `v` 前缀（如 `0.1.0`）；
   - 推送语义化标签 `git tag 0.1.0 && git push origin 0.1.0` 或在 GitHub Actions 手动运行 `workflow_dispatch`，自动构建并推送 `linux/amd64` + `linux/arm64` 镜像到 GHCR。
