# 爱快（iKuai）4.0 全量接口清单与家长控制映射手册

> 本文档基于官方开源项目 `ikuaidev/ikuai-cli` 源码系统梳理而成（已确认 `ikuai-cli` 仅包含爱快 4.0 `/api/v4.0` 接口，不含 3.x 接口），覆盖爱快 4.0 本地 RESTful API 全部 **13 大功能模块** 的接口路径、HTTP 方法、核心参数、响应特性及实机验证约束，供研发阶段查阅。

---

## 一、爱快 4.0 API 公共契约与兼容要点

### 1.1 基础协议与认证
- **Base Path**：`https://<router-ip>/api/v4.0`（支持 HTTPS，路由器本地管理口通常为自签名证书，客户端需支持跳过 TLS 校验）。
- **认证方式**：HTTP Header 携带 Bearer Token：
  ```http
  Authorization: Bearer <API_TOKEN>
  Content-Type: application/json
  Accept: application/json
  ```

### 1.2 通用响应信封与错误码
爱快 4.0 响应 JSON 信封结构：
```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "results": [],
  "rowid": 42
}
```
- **成功状态**：HTTP 2xx 且 `code == 0` 或 `code == 20000`。
- **数据字段优先级**：大多数接口返回 `data`；监控负载类接口（如 `/monitoring/cpu`）返回 `results`；创建接口（`POST`）常在顶层返回 `rowid`（可能为整数或字符串，需兼容解析）。
- **常见错误码**：
  - `2005`：字段包含非法字符（**实机验证**：`comment` 字段不仅禁止 `[`、`]`、`=` 等特殊字符，**也禁止包含空格**，仅允许字母/数字/下划线/短横线/中文，本项目统一使用 `ig_managed_p<id>`）。
  - `3001`：参数校验失败（响应体常带 `details: [{field, type, msg}]`；**实机验证**：MAC 规则的 `tagname` 有严格长度限制约 15~16 字符，超长会报 `参数错误: tagname`，本项目统一缩短为 `ig_<mac后6位>_<policyID>`）。
  - `3007`：Token 无效或已过期。
  - `1008`：会话已过期。

### 1.3 常见查询参数（分页 / 过滤 / 排序）
多数列表查询接口支持标准参数：
- `page`：页码（从 1 开始）
- `limit`：每页条数
- `filter`：精确过滤表达式（`field==value`，`&` 表示 AND，`,` 表示 OR）
- `order`：排序方向（`asc` | `desc`）
- `order_by`：排序字段
- `key` / `pattern`：部分接口支持模糊搜索字段及关键词
- *注意*：少数历史兼容监控接口（如 `downstream`、`cameras`、`switch`）使用 `TYPE=data`、`LIMIT=offset,size`、`OFFSET`、`ORDER`、`ORDER_BY`、`KEYWORDS`。

### 1.4 固件兼容性“避坑”指南（研发必读）
1. **裸 `nil` 非法 JSON**：部分爱快 4.0 固件响应中可能包含裸字面量 `nil`（而非 `null`），反序列化 JSON 前必须进行状态机式清洗（跳过引号字符串内部）。
2. **全量 `PUT` 更新**：大多数规则的 `PUT /{resource}/{id}` 要求提交完整对象字段，缺失字段可能被清空或报错；标准做法是先 `GET /{resource}/{id}` 获取原对象，合并变更字段后再 `PUT`。
3. **快速启停使用 `PATCH`**：规则的开关切换统一使用 `PATCH /{resource}/{id}`，请求体为 `{"enabled": "yes"}` 或 `{"enabled": "no"}`。
4. **嵌套对象结构规范**：地址、端口、MAC、域名、应用协议等字段常采用统一嵌套格式：
   ```json
   {"custom": ["值1", "值2"], "object": ["对象组名"]}
   ```
   部分固件在 `GET` 响应中会将空数组返回为 `{}`，再次 `PUT` 前必须将空 `{}` 规范化为 `[]`。
5. **时间规则字段结构**：MAC 控制、QoS、ACL、L7、URL 黑名单等规则均原生支持 `time` 字段：
   ```json
   {
     "custom": [
       {"type": "weekly", "weekdays": "1234567", "start_time": "00:00", "end_time": "23:59", "comment": ""}
     ],
     "object": ["time_obj_name"]
   }
   ```

---

## 二、家长控制核心能力与爱快 4.0 接口映射矩阵

| 家长控制能力 | 推荐核心接口 | 辅助/进阶接口 | 实现说明 |
| --- | --- | --- | --- |
| **1. 设备列表发现与状态** | `GET /monitoring/clients-online`<br>`GET /monitoring/clients-offline` | `GET /monitoring/clients-ip6-online`<br>`GET /network/dhcp/clients`<br>`GET/POST/PUT /security/terminals` | 聚合在线/离线设备（IP/MAC/主机名/实时速率），并可同步写入终端备注 |
| **2. 网络可用性控制（断网/放行）** | `CRUD + PATCH /security/mac-rules`<br>`GET /security/mac-mode` | `CRUD + PATCH /wireless/access-control/rules`<br>`CRUD + PATCH /security/acl-rules` | 依赖黑名单模式（`acl_mac=0`），按 MAC 下发全天或分时段断网；临时放行通过 `PATCH enabled=no` 秒级切换 |
| **3. 流量/带宽限制（QoS）** | `CRUD + PATCH /network/qos/mac` | `CRUD + PATCH /network/qos/ip` | 按 MAC 配置 `upload` / `download`（单位 Kbps）及 `time` 时间段；不依赖 IP 变化 |
| **4. 时间周期配置** | `CRUD /time-objects`<br>`GET /time-objects/ref` | 各规则内置 `time.custom` | 支持 `weekly`（星期+时间段）与 `date`（日期区间），可被多条规则复用 |
| **5. 应用与内容管控（进阶）** | `CRUD + PATCH /security/app-protocols/professional/rules`<br>`CRUD + PATCH /security/url-black/rules` | `CRUD + PATCH /security/domain-blacklist/rules`<br>`CRUD /domain-objects` | L7 层按应用（如抖音/游戏）分时段阻断；URL/域名黑名单按设备屏蔽不良网站 |
| **6. 流量配额与上网行为洞察** | `GET /monitoring/clients-traffic-summary`<br>`GET /monitoring/clients-traffic-load`<br>`GET /monitoring/clients/app-protocols/load` | `GET /log/url-visits`<br>`GET /monitoring/system` | 统计每日流量消耗触发配额熔断；查看孩子正在使用什么 App 及访问记录 |

---

## 三、爱快 4.0 全量接口清单（13 大模块）

> 注：下表中所有路径均默认省略公共前缀 `/api/v4.0`。`CRUD` 代表 `GET(列表)`、`GET /{id}(详情)`、`POST(创建)`、`PUT /{id}(全量更新)`、`DELETE /{id}(删除)`；`+ PATCH` 代表支持 `PATCH /{id}` 启停开关（`{"enabled":"yes"|"no"}`）。

---

### 模块 1：系统监控与终端状态（`monitor`）

| 序号 | 方法 | 接口路径 | 核心参数 / 关键返回字段 | 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- | --- |
| 1 | `GET` | `/monitoring/system` | — | 系统概览（CPU、内存、运行时间、版本、在线数） | 仪表盘路由器健康状态 |
| 2 | `GET` | `/monitoring/cpu` | `datetype(hour/day/week/month)`, `start_time`, `end_time`, `math(avg/max)` | CPU 负载历史曲线 | 系统监控 |
| 3 | `GET` | `/monitoring/memory` | 同上 | 内存使用历史曲线 | 系统监控 |
| 4 | `GET` | `/monitoring/disk` | 同上 | 磁盘使用历史曲线 | 系统监控 |
| 5 | `GET` | `/monitoring/cputemp` | 同上 | CPU 温度历史曲线 | 系统监控 |
| 6 | `GET` | `/monitoring/terminals` | 同上 | 终端数量历史曲线 | 家庭在线设备趋势 |
| 7 | `GET` | `/monitoring/connections` | 同上 | 连接数历史曲线 | 网络负载参考 |
| 8 | `GET` | `/monitoring/network` | 同上 | 全局网络带宽负载历史 | 家庭总流量趋势 |
| 9 | `GET` | `/monitoring/clients-online` | `page`, `limit`, `filter`, `key`, `pattern`；返回 `ip_addr`, `mac`, `hostname`, `interface`, `upload`, `download`, `connect_num`, `uptime`, `client_type`, `comment` | **在线 IPv4 客户端列表** | **核心**：设备发现、在线状态与实时速率 |
| 10 | `GET` | `/monitoring/clients-offline` | 同上；返回 `total_up`, `total_down`, `uptime`, `downtime` | **离线 IPv4 客户端列表** | **核心**：展示离线但已接入过的历史设备 |
| 11 | `GET` | `/monitoring/clients-ip6-online` | 同 `clients-online` | 在线 IPv6 客户端列表 | IPv6 终端补充发现 |
| 12 | `GET` | `/monitoring/clients-ip6-offline` | 同 `clients-offline` | 离线 IPv6 客户端列表 | IPv6 离线终端补充 |
| 13 | `GET` | `/monitoring/clients-traffic-summary` | `page`, `limit`；返回 `ip_addr`, `mac`, `sum_total_up`, `sum_total_down`, `sum_total` | **客户端累计流量汇总** | **核心**：每日流量配额计算与排行 |
| 14 | `GET` | `/monitoring/clients-traffic-load` | 必填 `ip`, `mac`；返回 `timestamp`, `upload`, `download`, `conn_num` | **单客户端近 5 分钟流量明细** | **核心**：单设备详情实时速率曲线 |
| 15 | `GET` | `/monitoring/clients/protocols` | 必填 `ip`, `mac`；可选 `starttime`, `stoptime` | 单客户端协议流量分布 | 设备行为分析 |
| 16 | `GET` | `/monitoring/clients/protocols/history-load` | 必填 `ip`, `mac`；可选 `starttime`, `stoptime` | 单客户端协议速率历史 | 设备行为分析 |
| 17 | `GET` | `/monitoring/clients/app-protocols/load` | 必填 `ip`, `mac`；可选 `limit`；返回 `appid`, `appname`, `conn_cnt`, `upload`, `download`, `total` | **单客户端正在使用的应用协议实时负载** | **核心**：识别孩子正在刷短视频/玩游戏 |
| 18 | `GET` | `/monitoring/app-traffic-summary` | `page`, `limit`；返回 `appname`, `appname_level1/2`, `total_up/down` | 全局应用流量汇总 | 家庭应用使用分布 |
| 19 | `GET` | `/monitoring/protocols` | 可选 `starttime`, `stoptime` | 全局协议分布 | 全局分析 |
| 20 | `GET` | `/monitoring/protocols/history-load` | 可选 `starttime`, `stoptime` | 全局协议速率历史 | 全局分析 |
| 21 | `GET` | `/monitoring/app-protocols/load` | `page`, `limit`, `order`, `order_by` | 全局应用协议实时负载 | 全局分析 |
| 22 | `GET` | `/monitoring/app-protocols/history-load` | 必填 `appids`（逗号分隔）；可选 `starttime`, `stoptime` | 指定应用协议的历史速率 | 热点应用趋势 |
| 23 | `GET` | `/monitoring/app-protocols/terminal-load` | 必填 `appid` | 正在访问指定应用的终端列表 | 反查谁在玩某游戏/应用 |
| 24 | `GET` | `/monitoring/interfaces-status` | — | WAN 接口在线状态 | 路由器状态 |
| 25 | `GET` | `/monitoring/interfaces-traffic` | — | 各接口实时流量 | 路由器状态 |
| 26 | `GET` | `/monitoring/interfaces-config` | — | 接口配置概览 | 路由器状态 |
| 27 | `GET` | `/monitoring/interfaces-physical` | — | 物理网卡状态 | 路由器状态 |
| 28 | `GET` | `/monitoring/interfaces-traffic-v6` | — | IPv6 接口流量 | 路由器状态 |
| 29 | `GET` | `/monitoring/wireless-statistics` | — | 无线统计信息 | 无线状态 |
| 30 | `GET` | `/monitoring/wireless-score` | — | 无线质量评分 | 无线状态 |
| 31 | `GET` | `/monitoring/wireless-traffic` | 可选 `apmac` | 按 AP 统计无线流量 | 无线监控 |
| 32 | `GET` | `/monitoring/ssid-clients` | 可选 `ssid` | 按 SSID 统计客户端分布 | 无线监控 |
| 33 | `GET` | `/monitoring/channel-clients` | 可选 `channel` | 按信道统计客户端分布 | 无线监控 |
| 34 | `GET` | `/monitoring/downstream` | `TYPE=data`, `LIMIT`, `OFFSET`, `status`, `device` | 下行网络设备发现列表 | 拓扑发现 |
| 35 | `GET` | `/monitoring/cameras` | `TYPE=data`, `LIMIT`, `OFFSET`, `status`, `KEYWORDS` | 局域网摄像头设备监控 | 设备识别 |
| 36 | `GET` | `/monitoring/switch` | `TYPE=data`, `LIMIT`, `OFFSET`, `status`, `KEYWORDS` | 交换机端口监控 | 拓扑发现 |
| 37 | `GET` | `/monitoring/flow-shunting` | `TYPE=data` | 流量分流监控 | 多线监控 |

---

### 模块 2：安全与访问控制（`security`）

| 序号 | 方法 | 接口路径 | 核心参数 / 关键字段 | 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- | --- |
| 1 | `GET / PUT` | `/security/mac-mode` | `acl_mac` (`0`=黑名单, `1`=白名单) | 获取/设置全局 MAC 过滤模式 | **核心**：下发断网规则前必须校验为黑名单模式 |
| 2 | `CRUD + PATCH` | `/security/mac-rules` | `tagname`, `mac`, `enabled`, `expires`, `time`, `comment` | **MAC 访问控制规则** | **核心**：按设备 MAC 实现一键断网与定时宵禁 |
| 3 | `CRUD + PATCH` | `/security/acl-rules` | `tagname`, `action(accept/drop/reject)`, `dir(forward/in/out)`, `protocol`, `src_addr`, `dst_addr`, `src_port`, `dst_port`, `prio`, `time`, `enabled` | IP 层 ACL 防火墙规则 | 精细阻断特定 IP/端口访问（如游戏服务器端口） |
| 4 | `CRUD + PATCH` | `/security/app-protocols/professional/rules` | `tagname`, `action`, `app_proto`（如`"抖音短视频"`）, `src_addr`, `dst_addr`, `prio`, `time`, `enabled` | **L7 应用层协议管控规则** | **进阶核心**：按设备+时间段拦截短视频/游戏/直播 App |
| 5 | `CRUD + PATCH` | `/security/url-black/rules` | `tagname`, `mode(0=精确,1=正则)`, `domain`, `src_addr`, `time`, `enabled` | **URL 黑名单规则** | **进阶核心**：屏蔽特定网站/不良内容 |
| 6 | `CRUD + PATCH` | `/security/domain-blacklist/rules` | `tagname`, `domain_group`, `enabled`, `comment` | 域名组黑名单规则 | 结合 `domain-objects` 批量屏蔽域名 |
| 7 | `CRUD + PATCH` | `/security/url-keywords/rules` | `tagname`, `mode(exact/vague)`, `src_url`, `ori_keyword`, `rep_keyword`, `hit_rate`, `prio`, `enabled` | URL 关键词替换规则 | 特殊内容管控 |
| 8 | `CRUD + PATCH` | `/security/url-redirect/rules` | `tagname`, `mode(exact/vague)`, `src_url`, `dst_url`, `hit_rate`, `prio`, `enabled` | URL 重定向规则 | 访问受限页时引导至提示页 |
| 9 | `CRUD + PATCH` | `/security/url-replace/rules` | `tagname`, `mode(exact/vague)`, `src_url`, `param_keyword`, `rep_keyword`, `hit_rate`, `prio`, `enabled` | URL 参数替换规则 | 特殊内容管控 |
| 10 | `CRUD + PATCH` | `/security/peerconn/rules` | `tagname`, `limits`, `protocol`, `src_addr`, `dst_port`, `enabled` | 单 IP 连接数限制 | 防止 P2P/下载占满家庭连接数 |
| 11 | `CRUD` | `/security/terminals` | `tagname`, `mac`, `comment`（无 PATCH） | **终端设备备注管理** | **核心**：将助手中设备别名同步到爱快路由器 |
| 12 | `GET / PUT` | `/security/advanced/config` | `noping_lan/wan`, `notracert`, `dos_lan`, `tcp_mss` 等 | 高级安全防护配置 | 路由器安全基线 |
| 13 | `GET / PUT` | `/security/secondary-route/config` | `nol2rt(0/1)`, `nol2rt_ip`, `ttl_num`, `time` | 防二级路由检测配置 | 防止绕过管控自接小路由 |

---

### 模块 3：QoS 带宽与流量控制（`qos`）

| 序号 | 方法 | 接口路径 | 核心参数 / 关键字段 | 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- | --- |
| 1 | `CRUD + PATCH` | `/network/qos/mac` | `tagname`, `mac_addr`(嵌套), `interface`, `upload`(Kbps), `download`(Kbps), `type`, `ip_type`, `time`, `enabled`, `comment` | **基于 MAC 的限速规则** | **核心**：按设备限速、分时段差异化限速、超额降速 |
| 2 | `CRUD + PATCH` | `/network/qos/ip` | `tagname`, `ip_addr`(嵌套), `interface`, `protocol`, `src_port`, `dst_port`, `upload`(Kbps), `download`(Kbps), `time`, `enabled` | 基于 IP/端口的限速规则 | 按网段或特定端口限速 |

---

### 模块 4：网络对象与时间对象（`objects`）

| 序号 | 方法 | 接口路径 | 核心参数 / 关键字段 | 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- | --- |
| 1 | `CRUD` | `/time-objects` | `group_name`, `group_value: [{type(weekly/date), weekdays, start_time, end_time, comment}]` | **时间周期对象** | **核心**：统一管理工作日/周末/寒暑假时间模板 |
| 2 | `GET` | `/time-objects/ref` | `group_name` | 查询引用该时间对象的规则 | 删除时间模板前的安全检查 |
| 3 | `CRUD` + `GET /ref` | `/mac-objects` | `group_name`, `group_value: [{mac}]` | MAC 地址组对象 | 将同一家庭成员的多台设备聚合为 MAC 组 |
| 4 | `CRUD` + `GET /ref` | `/ip-objects` | `group_name`, `group_value: [{ip}]` | IPv4 地址组对象 | 地址分组复用 |
| 5 | `CRUD` + `GET /ref` | `/ip6-objects` | `group_name`, `group_value: [{ipv6}]` | IPv6 地址组对象 | IPv6 地址分组复用 |
| 6 | `CRUD` + `GET /ref` | `/domain-objects` | `group_name`, `group_value: [{domain}]` | 域名组对象 | 配合域名黑名单批量屏蔽游戏/不良网站 |
| 7 | `CRUD` + `GET /ref` | `/port-objects` | `group_name`, `group_value: [{port}]` | 端口组对象 | 配合 ACL/QoS 使用 |
| 8 | `CRUD` + `GET /ref` | `/proto-objects` | `group_name`, `group_value: [{proto}]` | 协议组对象 | 配合 L7 规则使用 |

---

### 模块 5：网络与接口配置（`network`）

| 序号 | 方法 | 接口路径 | 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- |
| 1 | `GET` | `/interfaces/wan-config` | 查看 WAN 口配置（用于获取 QoS 可选接口） | 辅助获取路由接口列表 |
| 2 | `GET` | `/interfaces/wan-vlan-config` | 查看 WAN VLAN 配置 | 路由诊断 |
| 3 | `GET` | `/interfaces/lan-config` | 查看 LAN 口配置（网段、DHCP 状态） | 辅助识别家庭内网网段 |
| 4 | `GET` | `/interfaces/physical` | 查看物理网卡列表 | 路由诊断 |
| 5 | `GET / PUT` | `/network/dns/config` | 获取/设置 DNS 配置 | 可配置家长安全 DNS |
| 6 | `GET` | `/network/dns/stats` | 获取 DNS 统计信息 | 诊断 |
| 7 | `GET / POST / PUT / DELETE` | `/network/dns/proxy/rules` | DNS 反向代理/劫持规则 | 可将特定域名劫持至本机屏蔽页 |
| 8 | `CRUD + PATCH` | `/network/dhcp/services` | DHCP 服务配置管理 | 基础网络 |
| 9 | `POST` | `/network/dhcp/services:start` / `:stop` / `:restart` | 启动/停止/重启 DHCP 服务 | 基础网络 |
| 10 | `GET` | `/network/dhcp/clients` | 查看 DHCP 租约列表 | 辅助补充设备主机名与租约信息 |
| 11 | `GET / POST / PUT / PATCH / DELETE` | `/network/dhcp/static` | **DHCP 静态 IP 绑定** | **实用**：一键为孩子设备固定 IP，配合 L7/URL 规则生效 |
| 12 | `GET / PUT` | `/network/dhcp/access-control/mode` | DHCP 访问控制模式 | 防陌生设备接入 |
| 13 | `GET / POST / DELETE` | `/network/dhcp/access-control/rules` | DHCP 访问控制规则 | 防陌生设备获取 IP |
| 14 | `GET` | `/network/dhcp6/clients` | DHCPv6 客户端租约列表 | IPv6 设备补充 |
| 15 | `GET / PUT` | `/network/dhcp6/access-control/mode` | DHCPv6 访问控制模式 | IPv6 准入 |
| 16 | `CRUD + PATCH` | `/network/dhcp6/access-control/rules` | DHCPv6 访问控制规则 | IPv6 准入 |
| 17 | `GET / POST / PUT / PATCH / DELETE` | `/network/vlan` | VLAN 管理 | 儿童独立 VLAN 隔离（高阶） |
| 18 | `GET / POST / PUT / PATCH / DELETE` | `/network/nat/rules` | NAT 规则 | 基础网络 |
| 19 | `GET / POST / PUT / PATCH / DELETE` | `/network/dnat/rules` | DNAT 端口映射规则 | 基础网络 |
| 20 | `GET / POST / PUT / PATCH / DELETE` | `/network/dmz/rules` | DMZ 规则 | 基础网络 |
| 21 | `GET / PUT` | `/network/pppoe/services` | PPPoE 服务配置 | 基础网络 |

---

### 模块 6：无线与 AC 控制（`wireless`）

| 序号 | 方法 | 接口路径 | 核心参数 / 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- |
| 1 | `CRUD + PATCH` | `/wireless/access-control/rules` | `tagname`, `mode(0黑/1白)`, `lmac`, `lssid`, `lap`, `week`, `time`, `enabled`；无线黑白名单 | 若家庭使用爱快 AC/AP，可在 Wi-Fi 接入层直接定时踢出/禁连 |
| 2 | `CRUD + PATCH` | `/wireless/vlan/rules` | `tagname`, `vlanid`, `lmac`, `lssid`, `enabled`；无线 VLAN 绑定 | 按设备划分儿童 Wi-Fi VLAN |
| 3 | `GET` | `/network/ac/services` | 获取 AC 控制器配置 | 查看 AC 状态 |
| 4 | `POST` | `/network/ac/services:start` / `:stop` | 启动/停止 AC 服务 | AC 运维 |
| 5 | `GET` / `GET /{id}` / `PUT /{id}` | `/network/ac/ap-config` | 查看/修改 AP 配置（2.4G/5G SSID、密码、信道） | 可扩展“儿童专属 Wi-Fi 定时开关” |

---

### 模块 7：认证用户与套餐（`users`）

| 序号 | 方法 | 接口路径 | 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- |
| 1 | `GET` / `GET /{id}` | `/auth/online-users` | 查看认证在线会话（PPPoE/Web/VPN） | 认证用户监控 |
| 2 | `DELETE` | `/auth/online-users/{id}` | 踢下线指定认证用户 | 强制断网（认证模式下） |
| 3 | `CRUD` | `/auth/users` | 认证账号管理（支持 `upload`/`download` 限速、`expires` 过期时间、绑定 MAC） | 可选：家庭认证计费模式 |
| 4 | `CRUD` | `/auth/packages` | 认证套餐管理（时长、上下行限速） | 可选：时长套餐管理 |

---

### 模块 8：Web 认证服务（`auth-server`）

| 序号 | 方法 | 接口路径 | 作用说明 |
| --- | --- | --- | --- |
| 1 | `GET` | `/auth/web/services` | 获取 Web 认证服务配置（空闲超时、最大时长、认证方式等） |

---

### 模块 9：系统日志与上网行为日志（`log`）

> 所有日志接口均支持 `GET`（分页/搜索查询）与 `DELETE`（清空该类日志）。

| 序号 | 方法 | 接口路径 | 关键字段 / 作用说明 | 家长控制用途 |
| --- | --- | --- | --- | --- |
| 1 | `GET / DELETE` | `/log/url-visits` | `host`, `uri`, `appname`, `ip_addr`, `mac`, `timestamp`, `starttime`, `stoptime`, `pattern`；**URL 访问日志** | **进阶核心**：家长查看孩子访问过的网站与应用记录 |
| 2 | `GET / DELETE` | `/log/dhcp` | `msgtype`, `ip_addr`, `mac`, `hostname`；DHCP 分配日志 | 追踪新设备接入与 IP 变更 |
| 3 | `GET / DELETE` | `/log/wireless` | `action`, `mac`, `apmac`, `ssid`, `signal`；无线上下线日志 | 追踪无线设备上线/离线时间 |
| 4 | `GET / DELETE` | `/log/arp` | ARP 变更日志 | 排查防蹭网/ARP 异常 |
| 5 | `GET / DELETE` | `/log/auth` | 认证登录日志 | 认证审计 |
| 6 | `GET / DELETE` | `/log/pppoe` | PPPoE 拨号日志 | 排障 |
| 7 | `GET / DELETE` | `/log/system` | 系统运行日志 | 排障 |
| 8 | `GET / DELETE` | `/log/web_activity` | 爱快后台 Web 操作日志 | 安全审计（检测是否有人绕过助手改路由配置） |
| 9 | `GET / DELETE` | `/log/ddns` | DDNS 更新日志 | 排障 |
| 10 | `GET / DELETE` | `/log/notice` | 系统通知日志 | 告警参考 |

---

### 模块 10：路由与分流（`routing`）

| 序号 | 方法 | 接口路径 | 作用说明 |
| --- | --- | --- | --- |
| 1 | `CRUD + PATCH` | `/routing/static-routes` | 静态路由管理 |
| 2 | `CRUD + PATCH` | `/routing/domain-rules` | 域名分流规则 |
| 3 | `CRUD + PATCH` | `/routing/five-tuple-rules` | 五元组（协议/源目 IP/端口）多线分流规则 |
| 4 | `CRUD + PATCH` | `/routing/app-protocols` | 协议（L7）分流规则 |
| 5 | `CRUD + PATCH` | `/routing/load-balance-rules` | 多线负载分流规则 |
| 6 | `CRUD + PATCH` | `/routing/updown` | 上下行分流规则 |

---

### 模块 11：VPN 服务（`vpn`）

| 序号 | 方法 | 接口路径 | 作用说明 |
| --- | --- | --- | --- |
| 1 | `GET / PUT` | `/vpn/{pptp\|l2tp\|openvpn\|ikev2}/services` | 获取/更新 PPTP、L2TP、OpenVPN、IKEv2 服务端配置 |
| 2 | `CRUD + PATCH` | `/vpn/{pptp\|l2tp\|openvpn\|ikev2}/clients` | 管理上述 4 类 VPN 客户端（DELETE 同时用于踢下线） |
| 3 | `CRUD + PATCH` | `/vpn/ipsec/clients` | IPSec 客户端管理 |
| 4 | `CRUD + PATCH` | `/vpn/wireguard` | WireGuard 隧道管理 |
| 5 | `CRUD + PATCH` | `/vpn/wireguard/{tunnel_id}/peers` | WireGuard Peer 管理 |

---

### 模块 12：系统管理与运维（`system`）

| 序号 | 方法 | 接口路径 | 作用说明 |
| --- | --- | --- | --- |
| 1 | `GET / PUT` | `/system/basic/config` | 系统基础设置（时区、语言、端口、NAT 开关等） |
| 2 | `POST` | `/system/basic/ntp:sync` | 立即同步 NTP 时间（**重要**：确保路由器时间准确以保障周期策略准点生效） |
| 3 | `CRUD + PATCH` | `/system/reboot-schedules` | 定时重启计划 |
| 4 | `GET / PUT` | `/system/remote-access` | 远程访问配置（SSH/Web/Telnet 开关） |
| 5 | `GET / PUT` + `POST :start/:stop` | `/system/vrrp/config` / `/system/vrrp:start` / `:stop` | VRRP 高可用配置与启停 |
| 6 | `GET / PUT` | `/system/alg` | ALG 应用层网关配置 |
| 7 | `GET / PUT` | `/system/kernel-params` | 内核网络参数配置 |
| 8 | `GET` / `GET / PUT` | `/system/cpufreq` / `/system/cpufreq/mode` | CPU 频率查看与调频模式设置 |
| 9 | `GET` | `/system/disks` | 系统磁盘列表 |
| 10 | `GET` | `/system/files` | 系统文件列表 |
| 11 | `GET / POST / DELETE` + `POST :restore` | `/system/backup` / `/system/backup:restore` | 配置备份快照列表、创建、删除（`?srcfile=`）与恢复 |
| 12 | `GET / PUT` | `/system/backup-auto` | 自动备份策略 |
| 13 | `GET` + `POST :check/:start` + `GET :status` | `/system/upgrade` / `:check` / `:status` / `:start` | 固件版本检查与升级管理 |
| 14 | `CRUD` | `/system/web-admin/groups` | 爱快 Web 管理员分组管理 |
| 15 | `CRUD` | `/system/web-admin/accounts` | 爱快 Web 管理员账号管理 |
| 16 | `GET` / `PUT` | `/system/web-admin/password-status` / `/system/web-admin/password` | 管理员密码状态查询与密码修改 |

---

### 模块 13：高级应用服务（`advanced`）

| 序号 | 方法 | 接口路径 | 作用说明 |
| --- | --- | --- | --- |
| 1 | `CRUD + PATCH` | `/advanced-service/http-users` | HTTP 文件服务用户管理 |
| 2 | `GET / PUT` & `CRUD + PATCH` | `/advanced-service/ftp-config` & `/advanced-service/ftp-users` | FTP 服务端配置与用户管理 |
| 3 | `GET / PUT` & `CRUD + PATCH` | `/advanced-service/samba-config` & `/advanced-service/samba-users` | Samba 共享配置与用户管理 |
| 4 | `GET / PUT` | `/advanced-service/snmpd-config` | SNMPD 监控代理配置 |

---

## 四、爱快 4.0 实机联调验证结论

以下要点已在真实爱快 4.0 路由器上完成实机验证并固化至 `backend/internal/ikuai` SDK 中：
1. **终端发现与实时速率**：`GET /api/v4.0/monitoring/clients-online` 与 `clients-offline` 可正常返回 `mac`、`ip_addr`、`hostname`、`upload`/`download`（Byte/s），本项目按大写 MAC 聚合匹配。
2. **MAC 规则创建字段约束（重要）**：
   - `POST /api/v4.0/security/mac-rules` 成功返回顶层 `rowid`（如 `rowid=1`）；
   - `tagname` 长度必须控制在 **≤ 15 字符**（如 `ig_391021_3`），否则返回 `3001: 参数错误: tagname`；
   - `comment` 不允许包含空格、`[`、`]`、`=` 等符号（如 `ig_managed_p3`），否则返回 `2005: Invalid characters`。
3. **MAC 过滤模式检查**：`GET /api/v4.0/security/mac-mode` 返回 `acl_mac`（`0`=黑名单，`1`=白名单）；本系统在测试连通时自动检测并在白名单模式下向用户发出告警。
4. **规则启停与静默成功陷阱（重要）**：
   - `PATCH /api/v4.0/security/mac-rules/{id}` 对**已不存在的 `id`** 也会静默返回 `code: 0`，不可仅凭 `PATCH` 返回成功判定规则存在；本系统通过每 3 分钟拉取 `GET /security/mac-rules` 做存在性真值对账。
   - 同一 MAC 地址在 MAC 访问控制中不可重复创建冲突规则，本系统在手动强制断网时优先复用已有策略规则。
5. **Keep-Alive 短超时特性**：爱快 4.0 嵌入式 Web 服务 Keep-Alive 超时较短（约 10~15 秒），客户端复用超长空闲连接会报 `EOF`；SDK 已将 `IdleConnTimeout` 设为 `10s` 并为幂等请求增加遇 `EOF` 自动清池重试。
6. **爱快后台快捷跳转**：MAC 访问控制页面路径为 `<router_base_url>/#/macAccessControl`，前端规则卡片已支持一键直达。
