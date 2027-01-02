# 技术选型与详细技术方案 — ikuai-guardian

## 1. 技术选型与工程架构

### 1.1 后端：**Go 1.23+ (`Gin` + `GORM` + `glebarez/sqlite`)**
- 单二进制部署、低内存占用（~25-40MB），天然适合软路由/NAS/Docker 环境。
- 数据库采用纯 Go SQLite 驱动 `github.com/glebarez/sqlite`（零 CGO，支持跨平台编译），启动前先做数据目录可写性预检并开启 `WAL` 与 `busy_timeout=5000`。

### 1.2 前端：**TypeScript + React 19 + Vite + Tailwind CSS v4 + Lucide Icons**
- **主题系统**：基于 Tailwind CSS v4 与 `html.dark` 实现浅色 / 深色 / 跟随系统三态下拉切换，侧边栏自适应浅色/深色并固定视口高度（`h-screen sticky top-0`）。
- **静态内嵌**：`frontend/dist` 通过 `backend/web/embed.go` 内嵌至后端二进制，统一监听默认端口 **`:18680`**。

---

## 2. 爱快 4.0 SDK 适配层设计（`backend/internal/ikuai`）

结合 `ikuaidev/ikuai-cli` 源码与真机长期运行验证，SDK 层内置以下关键适配：

1. **连接复用与短超时防 `EOF` 容错**：
   - 按路由器缓存并复用 `*ikuai.Client`（`MaxIdleConnsPerHost: 4`）；
   - 将客户端 `IdleConnTimeout` 设为 **`10s`**（匹配爱快嵌入式 Web 服务短 Keep-Alive 超时），既保证同一轮连续请求复用 TLS 连接，又在跨 15 秒轮询前主动回收空闲连接；
   - 对 `GET / PUT / PATCH / DELETE` 遇 `EOF` / `connection reset` / `broken pipe` 时自动调用 `CloseIdleConnections()` 并重试 1 次。
2. **仅查在线终端减负**：提供 `ListOnlineClients`（仅调用 `GET /monitoring/clients-online`）专供 15 秒高频轮询，避免无谓请求 `clients-offline`。
3. **固件 `nil` 非法 JSON 清洗与响应归一化**：状态机清洗裸 `nil` 为 `null`；兼容 `code == 0 / 20000` 与顶层 `rowid`（整型/字符串）。
4. **实机验证字段约束**：
   - `tagname`：严格 ≤ 15 字符（如 `ig_<mac后6位>_<policyID>`、`ig_<mac后6位>_m`），避免 `3001` 参数错误；
   - `comment`：仅含字母数字下划线（`ig_managed_p<id>` / `ig_manual_d<id>`），避免 `2005` 非法字符错误。
5. **对称逆向清理（`CleanupManagedRules`）**：严格按 `ig_` 前缀过滤并清理托管规则，绝不触碰用户自有规则。

---

## 2.5 Home Assistant REST API 适配层设计（`backend/internal/homeassistant`）

基于 Home Assistant 官方 REST API（`https://developers.home-assistant.io/docs/api/rest/`），使用 `Authorization: Bearer <Long-Lived Access Token>` 认证：

1. **连通测试（`TestConnection`）**：依次请求 `GET /api/` 与 `GET /api/config`，返回 HA 版本、实例名称与延迟。
2. **多类型音箱与 TTS 自动发现（`DiscoverSpeakers`）**：拉取 `GET /api/states` 与 `GET /api/services`，自动识别并排序（在线优先）：
   - `media_player.*`：标准音箱（默认 `tts_speak`）；若检测到 `xiaomi_miot.intelligent_speaker` 服务且具备小米属性，自动识别为 `xiaomi_miot` 模式；
   - `notify.*`（如小米官方集成 `xiaomi_home` 暴露的 `notify.*_play_text`）：识别为 `notify` 模式；
   - `text.*`（如 `text.*_play_text`）：识别为 `text_play` 模式；
   - 同时发现全部 `tts.*` 实体与旧版 `tts.*_say` 服务作为可选 TTS 引擎。
3. **播报前离线预检与多模式分发（`Speak`）**：
   - 先请求 `GET /api/states/{entity_id}`：若实体不存在或处于离线态，直接返回 `ErrSpeakerOffline` 而不发无效服务调用；
   - 按 `speak_mode` 分发：`tts/speak`（HA 2023.5+）、`tts/<service>`（旧版 `*_say`）、`notify/send_message`（失败自动回退旧版 `notify/<service>`）、`text/set_value`、`xiaomi_miot/intelligent_speaker`。

---

## 3. 核心调度与业务实现

### 3.1 后台调度引擎（`backend/internal/scheduler`）

| 组件 | 触发机制 | 核心职责 |
| --- | --- | --- |
| **`WatchRestEngine`** | 每 15 秒 Tick + 策略/设备/节假日变更触发 | 复用路由器 Keep-Alive 客户端拉取 `clients-online` 与 `clients-traffic-summary`（顺带自动同步路由器在线/离线状态）→ 计算每台设备 **1 分钟（60 秒）真实平均速率（累计流量差值，不支持时降级为采样均值）** → 按设备聚合规则（跳过停用及处于 `manual_mode=allow/block` 的设备）→ 推进使用/暂停/强制休息状态机（稳态每 5 分钟落盘节流）→ **边沿触发**下发爱快 `PATCH` → 每 3 分钟拉取 `GET /security/mac-rules` 做存在性对账自愈 → 状态切换时写入 `execution` 动态 |
| **`HolidaySyncer`** | 启动后立即执行 + 每 24 小时定时 + 手动触发 | 从 `holiday-cn` 多 CDN 源同步当年及次年法定节假日与调休清单（不覆盖 `manual`），完成后调用 `OnHolidaysChanged()` 立即重算全部规则 |

### 3.2 实时状态计算（`ComputePolicyLiveStatus`）
- 每次查询 `GET /api/v1/devices` 时，后端实时结合当前时间、中国节假日表、`device.enabled`、`device.manual_mode` 与 `WatchRestState` 动态计算 `live_status`（`current_state`、`current_label`、`next_action_label`、`next_trigger_at`），实时校验时段边界与 `RestUntil`，并在开启计时循环时透出 `1分钟均速 xxx KB/s`。

### 3.3 统一规则数据结构（`WatchRestConfig`）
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
  "active_threshold_kbps": 50,
  "notification": {
    "enabled": true,
    "speakers": [
      { "entity_id": "media_player.xiaomi_l05c", "entity_name": "客厅小爱音箱", "speak_mode": "xiaomi_miot" },
      { "entity_id": "media_player.bedroom_speaker", "entity_name": "卧室音箱", "speak_mode": "tts_speak" }
    ],
    "tts_entity": "",
    "advance_minutes": 3,
    "notify_before_block": true,
    "notify_on_block": true,
    "notify_before_unblock": false,
    "notify_on_unblock": true,
    "notify_on_manual": true,
    "notify_on_rule_change": true,
    "template_before_block": "",
    "template_on_block": "",
    "template_before_unblock": "",
    "template_on_unblock": ""
  }
}
```

---

## 4. 后端 REST API 清单（`/api/v1`）

| 模块 | 方法与路径 | 说明 | 权限 |
| --- | --- | --- | --- |
| **健康检查** | `GET /api/v1/health` | 返回服务状态与版本号 | 公开 |
| **系统初始化** | `GET /api/v1/setup/status` | 检查是否已初始化、默认用户名与当前系统版本号 | 公开 |
| | `POST /api/v1/setup/init` | 首次设定管理员密码 | 仅未初始化时 |
| **认证与版本** | `POST /api/v1/auth/login` | 登录（支持 `remember_me` 签发 30 天 JWT） | 公开 |
| | `GET /api/v1/auth/me` | 获取当前登录用户信息 | 登录态 |
| | `POST /api/v1/auth/logout` | 退出登录并记录审计 | 登录态 |
| | `GET /api/v1/system/version-check` | 检测 GitHub 最新版本（6h 缓存，支持 `?refresh=true`） | 登录态 |
| **路由器管理** | `GET /api/v1/routers` | 获取已配置的爱快路由器列表（Token 脱敏） | 登录态 |
| | `POST / PUT / DELETE /api/v1/routers/:id` | 添加/编辑/逆向清理删除路由器（Token AES-GCM 加密） | `super_admin` |
| | `POST /api/v1/routers/:id/default` | 设为默认路由器 | `super_admin` |
| | `POST /api/v1/routers/:id/test` | 测试爱快连通性并返回 `mac_mode` 校验黑白名单 | `super_admin` |
| | `GET /api/v1/routers/:id/discover-clients` | 拉取指定路由器在线与离线终端列表 | `parent`+ |
| **设备与规则** | `GET /api/v1/devices` | 获取受控设备、关联规则及实时 `live_status` | 登录态 |
| | `POST / PUT / DELETE /api/v1/devices/:id` | 认领/编辑/逆向清理删除受控设备 | `parent`+ |
| | `PATCH /api/v1/devices/:id/toggle` | 切换设备启用/停用总开关 | `parent`+ |
| | `PATCH /api/v1/devices/:id/manual-mode` | 设置最高优先级手动模式（`allow` / `block` / `auto`） | `parent`+ |
| | `POST / PUT / DELETE /api/v1/devices/:id/policies/:policyId` | 创建/修改/逆向删除设备管控规则 | `parent`+ |
| | `PATCH /api/v1/devices/:id/policies/:policyId/toggle` | 启用/暂停单条规则 | `parent`+ |
| | `POST /api/v1/devices/:id/policies/:policyId/sync` | 手动立即重试同步规则到爱快 | `parent`+ |
| | `POST /api/v1/devices/:id/policies/:policyId/reset-state` | 手动重置使用/休息计时并恢复放行 | `parent`+ |
| **节假日管理** | `GET / POST / DELETE /api/v1/holidays` | 查询/手动覆盖/删除节假日记录 | 登录态 / `parent`+ |
| | `POST /api/v1/holidays/sync` | 手动触发同步中国法定节假日清单 | `parent`+ |
| **行为动态与审计** | `GET /api/v1/activities` | 查询行为动态（支持 `category` / `device_id` / `target_type` / `target_id` / `status` / `q`） | 登录态 |
| | `DELETE /api/v1/activities` | 清理指定天数（默认 30 天）前的历史日志 | `super_admin` |
| **Home Assistant 集成** | `GET /api/v1/integrations/homeassistant` | 获取平台级 HA 接入配置与状态（令牌脱敏） | 登录态 |
| | `PUT /api/v1/integrations/homeassistant` | 保存平台级 HA 地址、加密令牌、启停开关与默认 TTS 引擎 | `super_admin` |
| | `POST /api/v1/integrations/homeassistant/test` | 测试 HA 连通性并返回版本、音箱数量与 TTS 引擎列表 | `super_admin` |
| | `GET /api/v1/integrations/homeassistant/speakers` | 实时从 HA 拉取可语音播报音箱实体与 TTS 引擎列表 | `parent`+ |
| | `POST /api/v1/integrations/homeassistant/test-speak` | 向指定音箱发送测试语音并写入执行日志 | `parent`+ |

---

## 5. 测试与发布规范

1. **后端单元测试**（`go test -v ./...`）：覆盖语义化版本比对、使用/暂停/清零/强制休息状态机、跨午夜前一天节假日判定、同设备多规则协同聚合、60 秒流媒体缓冲防抖、1 分钟真实均速（含累计流量回绕与降级回退）、Home Assistant 音箱发现/离线检测/多模式播报分发以及语音通知模板渲染与去重逻辑。
2. **发布流程**：版本号不带 `v` 前缀（如 `0.2.0`），推送语义化标签 `git tag -a 0.2.0 -m "Release 0.2.0" && git push origin 0.2.0` 自动构建并推送 `linux/amd64` + `linux/arm64` 镜像至 GHCR。
