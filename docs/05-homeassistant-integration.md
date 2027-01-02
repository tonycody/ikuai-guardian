# Home Assistant 语音通知集成手册 — ikuai-guardian

> 本文档说明 `ikuai-guardian` 如何对接本地 **Home Assistant**（REST API：`https://developers.home-assistant.io/docs/api/rest/`），实现多音箱自动发现、并发语音提醒、离线预检与审计日志追踪。

---

## 一、接入准备（在 Home Assistant 中获取令牌）

1. 登录你的 Home Assistant 网页端（如 `http://10.10.10.2:8123`）。
2. 点击左下角 **个人资料（用户名）** → 切换到 **安全（Security）** 标签页。
3. 滚动到底部 **长期访问令牌（Long-Lived Access Tokens）** → 点击 **创建令牌**，名称填 `ikuai-guardian`，复制生成的令牌。
4. 进入 `ikuai-guardian` **系统设置 → Home Assistant 语音通知接入**：
   - 勾选「启用 Home Assistant 语音通知集成」；
   - 填写服务地址（如 `http://10.10.10.2:8123`）与长期访问令牌（后端使用 **AES-256-GCM** 加密落库）；
   - 点击 **测试连接并发现音箱** 验证连通性，确认无误后点击 **保存配置**。

---

## 二、支持的音箱类型与 HA API 映射

系统调用 `GET /api/states` 与 `GET /api/services` 自动发现家庭中可用于语音播报的音箱实体，并同时兼容以下 4 种主流接入方式：

| 音箱类型 / 集成 | HA 实体域 | 识别方式 (`speak_mode`) | 底层调用的 HA 服务接口 | 是否需要 HA TTS 引擎 |
| --- | --- | --- | --- | --- |
| **标准音箱**（HomePod / Sonos / Google Home / DLNA 等） | `media_player.*` | `tts_speak` | `POST /api/services/tts/speak`（HA 2023.5+）或 `POST /api/services/tts/<name>_say`（旧版服务） | **需要**（自动发现或手动指定默认 TTS） |
| **小米官方集成（`xiaomi_home`）小爱音箱** | `notify.*` | `notify` | 优先 `POST /api/services/notify/send_message`（HA 2024.5+），404/400 时自动回退 `POST /api/services/notify/<service>` | **不需要**（小爱自带语音合成） |
| **文本播报实体（`xiaomi_home` / `xiaomi_miot`）** | `text.*` | `text_play` | `POST /api/services/text/set_value`（`{"entity_id": "...", "value": "播报内容"}`） | **不需要** |
| **第三方 `xiaomi_miot` 小爱音箱** | `media_player.*` | `xiaomi_miot` | `POST /api/services/xiaomi_miot/intelligent_speaker`（`text`, `execute: false`, `silent: false`） | **不需要** |

---

## 三、全量触发时机、默认文案与去重机制

每条设备规则可独立开启语音通知并 **多选多个音箱**（触发时所有已选音箱通过独立 Goroutine **并发同时播报**）：

| 触发时机 | 配置字段 | 审计动作 (`action`) | 默认播报文案（未填自定义模板时自动选用） | 防重复去重策略 |
| --- | --- | --- | --- | --- |
| **即将断网前**（提前 `N` 分钟） | `notify_before_block` | `notify.before_block` | 计时循环：`{device}还有{minutes}分钟即将进入强制休息，请提前做好准备`<br>时段到期：`{device}还有{minutes}分钟即将断网，请提前做好准备` | 计时循环按单次使用周期去重（进入休息或清零后重置）；时段到期按目标时刻去重 |
| **已断网 / 进入强制休息** | `notify_on_block` | `notify.on_block` | 强制休息：`{device}使用时间已满，请休息{minutes}分钟`<br>时段到期：`{device}可用时段已结束，已自动断网` | 仅在状态由放行真实跃迁至断网时触发 |
| **即将恢复上网前**（提前 `N` 分钟） | `notify_before_unblock` | `notify.before_unblock` | `{device}还有{minutes}分钟即将恢复上网` | 按 `RestUntil` 或下一次允许窗口起点时刻去重 |
| **已解除断网 / 恢复上网** | `notify_on_unblock` | `notify.on_unblock` | 休息结束：`{device}休息时间已满，已恢复上网`<br>时段恢复：`{device}已进入允许时段，已恢复上网` | 仅在状态由断网真实跃迁至放行时触发 |
| **手动允许 / 禁止 / 取消覆盖** | `notify_on_manual` | `notify.manual_allow`<br>`notify.manual_block`<br>`notify.manual_auto` | 允许：`{device}已手动允许上网`<br>禁止：`{device}已手动禁止上网`<br>取消允许：`{device}已取消手动允许上网，恢复按规则自动控制`<br>取消禁止：`{device}已取消手动禁止上网，恢复按规则自动控制` | 同设备多规则选中同一音箱时按 `entity_id` 去重，只播报一次 |
| **重置计时 / 规则或设备启停** | `notify_on_rule_change` | `notify.rule_reset`<br>`notify.rule_change` | 重置：`{device}使用计时已重置，可重新开始使用`<br>启停：`{device}管控规则已启用/已暂停` / `{device}网络管控已启用/已停用` | 同设备多规则按 `entity_id` 去重 |
| **试播测试** | — | `notify.test` | `{device}语音通知测试，收到请放心。` | 手动点击触发，多音箱并发测试并汇总明细 |

> **自定义模板变量**：支持 `{device}`（设备名称）、`{minutes}`（剩余/休息分钟数）、`{rule}`（规则名称）。

---

## 四、音箱离线校验与异步防阻塞保障

1. **播报前在线预检与全状态离线识别**：
   - 通用离线态：实体不存在（`404`）或状态为 `unavailable` / `offline` / `disconnected` / `dead`，或实体属性中 `available=false` / `online=false` / `connected=false` / `status=offline`，均直接判定离线（`ErrSpeakerOffline`）；
   - `media_player.*`：额外将 `off` / `unknown` / 空状态判定为离线/已关机不可播报；
   - `notify.*` / `text.*`：兼容 Home Assistant `NotifyEntity` 首次触发前为 `unknown` 的原生行为，同时在音箱发现阶段自动关联扫描同物理设备前缀（如 `xiaomi_cn_<did>_<model>`）的其它实体，若同设备关联实体已 `unavailable` 则准确标为离线。
2. **异步非阻塞执行**：语音通知全部在独立 Goroutine 中执行（单次请求 10 秒超时），无论 HA 响应慢、断网还是音箱离线，都**绝不影响**爱快路由器的定时断网与放行。
3. **完整行为审计**：每个音箱的播报结果（成功或离线/异常失败原因 + 原计划播报文案）均会独立写入 `audit_logs`（`category = execution`），可在全局「审计与动态」或设备/规则动态弹窗中查看。

---

## 五、常见问题排查

| 现象 | 可能原因与排查方法 |
| --- | --- |
| 测试连接报 `401` | 长期访问令牌错误、已被撤销或前后带多余字符，请重新创建令牌并粘贴保存 |
| 音箱列表为空 | 检查 HA 中是否已添加 `media_player`、`xiaomi_home` (`notify`/`text`) 或 `xiaomi_miot` 实体 |
| 播报日志显示「当前离线」 | 音箱断电、Wi-Fi 断开或在 HA 中状态变为 `unavailable`，恢复音箱在线后即可正常播报 |
| 标准 `media_player` 播报失败 | HA 中尚未安装/启用 TTS 引擎（如 `edge_tts` / `piper` / `cloud`），请在 HA 集成中添加 TTS 并在系统设置指定默认 TTS 引擎 |
| Docker 部署连不上 HA | 确保 `ikuai-guardian` 容器所在网络能访问 HA 宿主机 IP（同机部署时请使用宿主机局域网 IP 而非 `127.0.0.1`） |
