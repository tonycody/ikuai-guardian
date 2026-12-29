import { FormEvent, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  Plus,
  Router as RouterIcon,
  Laptop,
  Smartphone,
  Tablet,
  Tv,
  Gamepad2,
  ShieldAlert,
  Sliders,
  Trash2,
  RefreshCw,
  CheckCircle2,
  AlertCircle,
  Search,
  Ban,
  Gauge,
  Timer,
  RotateCcw,
  X,
  Power,
} from 'lucide-react'
import {
  apiRequest,
  ControlPolicy,
  DiscoveredClient,
  ManagedDevice,
  RouterConfig,
  UserInfo,
  WatchRestConfig,
} from '../lib/api'

const DEVICE_TYPES = [
  { value: 'phone', label: '手机', icon: Smartphone },
  { value: 'tablet', label: '平板', icon: Tablet },
  { value: 'pc', label: '电脑', icon: Laptop },
  { value: 'tv', label: '电视', icon: Tv },
  { value: 'game', label: '游戏机', icon: Gamepad2 },
  { value: 'other', label: '其他', icon: Laptop },
]

const WEEKDAY_OPTIONS = [
  { code: '1', label: '一' },
  { code: '2', label: '二' },
  { code: '3', label: '三' },
  { code: '4', label: '四' },
  { code: '5', label: '五' },
  { code: '6', label: '六' },
  { code: '7', label: '日' },
]

function DeviceTypeIcon({ type }: { type: string }) {
  const found = DEVICE_TYPES.find((t) => t.value === type)
  const Icon = found?.icon ?? Laptop
  return <Icon className="w-5 h-5 text-slate-600" />
}

function parseWatchRestConfig(raw?: string): WatchRestConfig | null {
  if (!raw) return null
  try {
    return JSON.parse(raw) as WatchRestConfig
  } catch {
    return null
  }
}

function formatWatchRestSummary(p: ControlPolicy) {
  const cfg = parseWatchRestConfig(p.extra_config)
  if (!cfg) return '观影休息规则'
  const parts: string[] = []
  const scope = cfg.date_scope || (cfg.block_workdays ? 'holiday' : 'all')
  if (scope === 'holiday') parts.push('仅节假日')
  else if (scope === 'workday') parts.push('仅工作日')
  else if (scope === 'custom_range') parts.push(`${cfg.date_start || ''} ~ ${cfg.date_end || ''}`)
  else parts.push('每天（工作日+节假日）')

  const isAllDay = cfg.date_scope ? cfg.all_day : !!cfg.holiday_all_day
  const st = cfg.start_time || cfg.holiday_start || '07:00'
  const et = cfg.end_time || cfg.holiday_end || '21:00'
  parts.push(isAllDay ? '全天可用' : `${st}~${et} 可用`)

  if (cfg.watch_limit_min > 0) {
    parts.push(`看 ${cfg.watch_limit_min} 分钟休 ${cfg.rest_duration_min} 分钟`)
  }
  return parts.join(' · ')
}

function formatWatchRestLiveBadge(p: ControlPolicy) {
  const st = p.watch_rest_state
  const cfg = parseWatchRestConfig(p.extra_config)
  if (!st || !cfg) return null
  const watchMin = Math.floor(st.accumulated_watch_sec / 60)
  const idleMin = Math.floor(st.accumulated_idle_sec / 60)
  switch (st.state) {
    case 'watching':
      return {
        cls: 'bg-emerald-100 text-emerald-800',
        text: `观看中：已看 ${watchMin}/${cfg.watch_limit_min} 分钟`,
      }
    case 'paused':
      return {
        cls: 'bg-amber-100 text-amber-800',
        text: `暂停中：已看 ${watchMin}/${cfg.watch_limit_min} 分 · 已关机 ${idleMin}/${cfg.rest_duration_min} 分`,
      }
    case 'resting': {
      const until = st.rest_until ? new Date(st.rest_until).toLocaleTimeString() : ''
      return {
        cls: 'bg-rose-100 text-rose-800',
        text: `强制休息中（已断网，${until} 恢复）`,
      }
    }
    case 'blocked_window':
      return { cls: 'bg-slate-200 text-slate-700', text: '非允许时段（已断网）' }
    default:
      return { cls: 'bg-slate-100 text-slate-600', text: '空闲待机（0 分钟）' }
  }
}

function formatSchedule(p: ControlPolicy) {
  if (p.policy_type === 'watch_rest') return formatWatchRestSummary(p)
  if (p.schedule_type === 'always') return '全天生效 (00:00 - 23:59)'
  if (p.schedule_type === 'date') return `日期区间：${p.start_time} ~ ${p.end_time}`
  const days = p.weekdays
    .split('')
    .map((d) => WEEKDAY_OPTIONS.find((w) => w.code === d)?.label ?? d)
    .join('、')
  return `每周${days} ${p.start_time} - ${p.end_time}`
}

export function DevicesPage({ user }: { user: UserInfo }) {
  const [routers, setRouters] = useState<RouterConfig[]>([])
  const [devices, setDevices] = useState<ManagedDevice[]>([])
  const [selectedRouterFilter, setSelectedRouterFilter] = useState<number | 'all'>('all')
  const [loading, setLoading] = useState(true)
  const [msg, setMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null)

  // Add Controlled Device Modal
  const [addModalOpen, setAddModalOpen] = useState(false)
  const [addMode, setAddMode] = useState<'discover' | 'manual'>('discover')
  const [targetRouterId, setTargetRouterId] = useState<number>(0)
  const [discovering, setDiscovering] = useState(false)
  const [discoveredClients, setDiscoveredClients] = useState<DiscoveredClient[]>([])
  const [discoverErr, setDiscoverErr] = useState('')
  const [searchKeyword, setSearchKeyword] = useState('')

  // Selected/Form device fields
  const [mac, setMac] = useState('')
  const [alias, setAlias] = useState('')
  const [hostname, setHostname] = useState('')
  const [lastIp, setLastIp] = useState('')
  const [deviceType, setDeviceType] = useState('phone')
  const [isProtected, setIsProtected] = useState(false)
  const [isOnline, setIsOnline] = useState(false)
  const [creatingDevice, setCreatingDevice] = useState(false)

  // Policy Management Modal for a specific Device
  const [activeDevice, setActiveDevice] = useState<ManagedDevice | null>(null)
  const [policyName, setPolicyName] = useState('')
  const [policyType, setPolicyType] = useState<'block' | 'qos' | 'watch_rest'>('watch_rest')
  const [uploadKbps, setUploadKbps] = useState(2048)
  const [downloadKbps, setDownloadKbps] = useState(5120)
  const [scheduleType, setScheduleType] = useState<'always' | 'weekly' | 'date'>('weekly')
  const [selectedWeekdays, setSelectedWeekdays] = useState<string[]>(['1', '2', '3', '4', '5'])
  const [startTime, setStartTime] = useState('22:00')
  const [endTime, setEndTime] = useState('07:00')
  // Watch-Rest (TV Mode) fields
  const [wrDateScope, setWrDateScope] = useState<'holiday' | 'workday' | 'all' | 'custom_range'>('holiday')
  const [wrDateStart, setWrDateStart] = useState('2026-07-01')
  const [wrDateEnd, setWrDateEnd] = useState('2026-08-31')
  const [wrAllDay, setWrAllDay] = useState(false)
  const [wrStartTime, setWrStartTime] = useState('07:00')
  const [wrEndTime, setWrEndTime] = useState('21:00')
  const [watchLimitMin, setWatchLimitMin] = useState(40)
  const [restDurationMin, setRestDurationMin] = useState(15)
  const [activeThresholdKBps, setActiveThresholdKBps] = useState(50)
  const [savingPolicy, setSavingPolicy] = useState(false)

  const canManage = user.role === 'super_admin' || user.role === 'parent'

  const loadAll = async () => {
    setLoading(true)
    try {
      const [routerList, deviceList] = await Promise.all([
        apiRequest<RouterConfig[]>('/routers'),
        apiRequest<ManagedDevice[]>('/devices'),
      ])
      setRouters(routerList)
      setDevices(deviceList)
      if (activeDevice) {
        const refreshed = deviceList.find((d) => d.id === activeDevice.id) || null
        setActiveDevice(refreshed)
      }
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '加载数据失败' })
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadAll()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const filteredDevices = useMemo(() => {
    if (selectedRouterFilter === 'all') return devices
    return devices.filter((d) => d.router_id === selectedRouterFilter)
  }, [devices, selectedRouterFilter])

  const filteredDiscovered = useMemo(() => {
    const kw = searchKeyword.trim().toLowerCase()
    if (!kw) return discoveredClients
    return discoveredClients.filter(
      (c) =>
        c.mac.toLowerCase().includes(kw) ||
        c.ip_addr.toLowerCase().includes(kw) ||
        c.hostname.toLowerCase().includes(kw) ||
        c.comment.toLowerCase().includes(kw),
    )
  }, [discoveredClients, searchKeyword])

  const openAddDeviceModal = () => {
    const defaultRouter =
      selectedRouterFilter !== 'all'
        ? selectedRouterFilter
        : routers.find((r) => r.is_default)?.id ?? routers[0]?.id ?? 0
    setTargetRouterId(defaultRouter)
    setAddMode('discover')
    setDiscoveredClients([])
    setDiscoverErr('')
    setSearchKeyword('')
    setMac('')
    setAlias('')
    setHostname('')
    setLastIp('')
    setDeviceType('phone')
    setIsProtected(false)
    setIsOnline(false)
    setAddModalOpen(true)
  }

  const handleDiscoverClients = async (rid: number) => {
    if (!rid) return
    setDiscovering(true)
    setDiscoverErr('')
    setDiscoveredClients([])
    try {
      const data = await apiRequest<{ clients: DiscoveredClient[] }>(
        `/routers/${rid}/discover-clients`,
      )
      setDiscoveredClients(data.clients || [])
      if (!data.clients || data.clients.length === 0) {
        setDiscoverErr('该路由器暂未返回任何在线或离线终端')
      }
    } catch (err) {
      setDiscoverErr(err instanceof Error ? err.message : '拉取终端列表失败')
    } finally {
      setDiscovering(false)
    }
  }

  const pickDiscoveredClient = (cl: DiscoveredClient) => {
    setMac(cl.mac)
    setHostname(cl.hostname)
    setLastIp(cl.ip_addr)
    setIsOnline(cl.is_online)
    setAlias(cl.comment || cl.hostname || cl.mac)
  }

  const handleCreateDevice = async (e: FormEvent) => {
    e.preventDefault()
    if (!targetRouterId) return
    setMsg(null)
    setCreatingDevice(true)
    try {
      await apiRequest('/devices', {
        method: 'POST',
        body: JSON.stringify({
          router_id: targetRouterId,
          mac,
          alias,
          hostname,
          last_ip: lastIp,
          device_type: deviceType,
          is_protected: isProtected,
          is_online: isOnline,
        }),
      })
      setMsg({ type: 'ok', text: `已创建控制设备「${alias || mac}」` })
      setAddModalOpen(false)
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '创建控制设备失败' })
    } finally {
      setCreatingDevice(false)
    }
  }

  const handleToggleDevice = async (d: ManagedDevice) => {
    setMsg(null)
    try {
      const next = !d.enabled
      await apiRequest(`/devices/${d.id}/toggle`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: next }),
      })
      setMsg({
        type: 'ok',
        text: next
          ? `已启用设备「${d.alias}」，其配置的规则已实时生效`
          : `已停用设备「${d.alias}」，其规则已失效且设备不再受控`,
      })
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '切换设备状态失败' })
    }
  }

  const handleDeleteDevice = async (d: ManagedDevice) => {
    if (
      !window.confirm(
        `确定要移除控制设备「${d.alias}」(${d.mac}) 吗？\n系统将同步逆向删除该设备在爱快路由器上配置的全部规则。`,
      )
    ) {
      return
    }
    setMsg(null)
    try {
      await apiRequest(`/devices/${d.id}`, { method: 'DELETE' })
      setMsg({ type: 'ok', text: `已移除控制设备「${d.alias}」并清理爱快规则` })
      await loadAll()
    } catch (err) {
      const errText = err instanceof Error ? err.message : '删除失败'
      if (
        window.confirm(
          `逆向清理爱快规则失败：\n${errText}\n\n是否强制仅删除本地设备与规则记录？`,
        )
      ) {
        try {
          await apiRequest(`/devices/${d.id}?force=true`, { method: 'DELETE' })
          setMsg({ type: 'ok', text: `已强制移除本地设备「${d.alias}」` })
          await loadAll()
        } catch (err2) {
          setMsg({ type: 'err', text: err2 instanceof Error ? err2.message : '强制删除失败' })
        }
      } else {
        setMsg({ type: 'err', text: errText })
      }
    }
  }

  const toggleWeekday = (code: string) => {
    setSelectedWeekdays((prev) =>
      prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code].sort(),
    )
  }

  const handleCreatePolicy = async (e: FormEvent) => {
    e.preventDefault()
    if (!activeDevice) return
    setMsg(null)
    setSavingPolicy(true)
    try {
      const created = await apiRequest<ControlPolicy>(`/devices/${activeDevice.id}/policies`, {
        method: 'POST',
        body: JSON.stringify({
          name: policyName,
          policy_type: policyType,
          upload_kbps: policyType === 'qos' ? Number(uploadKbps) : 0,
          download_kbps: policyType === 'qos' ? Number(downloadKbps) : 0,
          schedule_type: scheduleType,
          weekdays: selectedWeekdays.join('') || '1234567',
          start_time: startTime,
          end_time: endTime,
          enabled: true,
          watch_rest_config:
            policyType === 'watch_rest'
              ? {
                  date_scope: wrDateScope,
                  date_start: wrDateScope === 'custom_range' ? wrDateStart : '',
                  date_end: wrDateScope === 'custom_range' ? wrDateEnd : '',
                  all_day: wrAllDay,
                  start_time: wrStartTime,
                  end_time: wrEndTime,
                  watch_limit_min: Number(watchLimitMin),
                  rest_duration_min: Number(restDurationMin),
                  active_threshold_kbps: Number(activeThresholdKBps),
                }
              : undefined,
        }),
      })
      setPolicyName('')
      if (created.sync_status === 'synced') {
        setMsg({ type: 'ok', text: `规则「${created.name}」已保存并同步至爱快路由器` })
      } else {
        setMsg({
          type: 'err',
          text: `规则已保存到本地，但下发爱快失败：${created.sync_error || '请检查路由连通性后重试同步'}`,
        })
      }
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '创建规则失败' })
    } finally {
      setSavingPolicy(false)
    }
  }

  const handleTogglePolicy = async (p: ControlPolicy) => {
    setMsg(null)
    try {
      await apiRequest(`/devices/${p.device_id}/policies/${p.id}/toggle`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: !p.enabled }),
      })
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '切换规则状态失败' })
    }
  }

  const handleSyncPolicy = async (p: ControlPolicy) => {
    setMsg(null)
    try {
      const updated = await apiRequest<ControlPolicy>(
        `/devices/${p.device_id}/policies/${p.id}/sync`,
        { method: 'POST' },
      )
      if (updated.sync_status === 'synced') {
        setMsg({ type: 'ok', text: `规则「${p.name}」同步成功` })
      } else {
        setMsg({ type: 'err', text: `同步失败：${updated.sync_error}` })
      }
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '同步失败' })
    }
  }

  const handleResetWatchRest = async (p: ControlPolicy) => {
    setMsg(null)
    try {
      await apiRequest(`/devices/${p.device_id}/policies/${p.id}/reset-state`, { method: 'POST' })
      setMsg({ type: 'ok', text: `已重置规则「${p.name}」的观看与休息计时` })
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '重置失败' })
    }
  }

  const handleDeletePolicy = async (p: ControlPolicy) => {
    if (!window.confirm(`确定要删除规则「${p.name}」吗？系统将同步删除爱快路由器上的对应规则。`)) return
    setMsg(null)
    try {
      await apiRequest(`/devices/${p.device_id}/policies/${p.id}`, { method: 'DELETE' })
      setMsg({ type: 'ok', text: `已删除规则「${p.name}」并同步清理爱快规则` })
      await loadAll()
    } catch (err) {
      const errText = err instanceof Error ? err.message : '删除规则失败'
      if (
        window.confirm(
          `逆向删除爱快规则失败：\n${errText}\n\n是否强制仅删除本地规则记录？`,
        )
      ) {
        try {
          await apiRequest(`/devices/${p.device_id}/policies/${p.id}?force=true`, {
            method: 'DELETE',
          })
          setMsg({ type: 'ok', text: `已强制删除本地规则「${p.name}」` })
          await loadAll()
        } catch (err2) {
          setMsg({ type: 'err', text: err2 instanceof Error ? err2.message : '强制删除失败' })
        }
      } else {
        setMsg({ type: 'err', text: errText })
      }
    }
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">设备管理</h1>
          <p className="text-sm text-slate-500 mt-1">
            基于「路由器 + 设备」维度：先从指定爱快路由选择终端创建控制设备，再针对该设备配置断网、限速与时间周期规则。
          </p>
        </div>
        {canManage && routers.length > 0 && (
          <button
            onClick={openAddDeviceModal}
            className="inline-flex items-center gap-2 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-medium rounded-lg transition-colors cursor-pointer"
          >
            <Plus className="w-4 h-4" />
            添加控制设备
          </button>
        )}
      </div>

      {/* Feedback Banner */}
      {msg && (
        <div
          className={`flex items-center gap-2 p-3.5 rounded-xl text-sm border ${
            msg.type === 'ok'
              ? 'bg-emerald-50 text-emerald-800 border-emerald-200'
              : 'bg-rose-50 text-rose-700 border-rose-200'
          }`}
        >
          {msg.type === 'ok' ? (
            <CheckCircle2 className="w-4 h-4 shrink-0" />
          ) : (
            <AlertCircle className="w-4 h-4 shrink-0" />
          )}
          <span>{msg.text}</span>
        </div>
      )}

      {/* Router Dimension Filter Bar */}
      {routers.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => setSelectedRouterFilter('all')}
            className={`px-3.5 py-1.5 rounded-lg text-sm font-medium transition-colors cursor-pointer ${
              selectedRouterFilter === 'all'
                ? 'bg-slate-900 text-white'
                : 'bg-white text-slate-600 border border-slate-200 hover:bg-slate-100'
            }`}
          >
            全部路由 ({devices.length})
          </button>
          {routers.map((r) => {
            const count = devices.filter((d) => d.router_id === r.id).length
            return (
              <button
                key={r.id}
                onClick={() => setSelectedRouterFilter(r.id)}
                className={`inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg text-sm font-medium transition-colors cursor-pointer ${
                  selectedRouterFilter === r.id
                    ? 'bg-emerald-600 text-white'
                    : 'bg-white text-slate-600 border border-slate-200 hover:bg-slate-100'
                }`}
              >
                <RouterIcon className="w-3.5 h-3.5" />
                {r.name} ({count})
              </button>
            )
          })}
        </div>
      )}

      {/* Main Content */}
      {loading ? (
        <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
          正在加载设备列表...
        </div>
      ) : routers.length === 0 ? (
        <div className="bg-white rounded-xl border border-dashed border-slate-300 p-10 text-center">
          <RouterIcon className="w-10 h-10 text-slate-300 mx-auto mb-3" />
          <p className="text-sm font-medium text-slate-700">尚未配置爱快路由器</p>
          <p className="text-xs text-slate-500 mt-1 mb-4">
            请先前往「路由器管理」添加至少一台爱快 4.0 路由器，再选择其下属设备进行管控。
          </p>
          <Link
            to="/routers"
            className="inline-flex items-center gap-2 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-medium rounded-lg"
          >
            前往添加路由器
          </Link>
        </div>
      ) : filteredDevices.length === 0 ? (
        <div className="bg-white rounded-xl border border-dashed border-slate-300 p-10 text-center">
          <Laptop className="w-10 h-10 text-slate-300 mx-auto mb-3" />
          <p className="text-sm font-medium text-slate-700">当前路由维度下暂无受控设备</p>
          <p className="text-xs text-slate-500 mt-1 mb-4">
            点击上方「添加控制设备」，从爱快路由器终端列表中挑选需要管控的设备。
          </p>
          {canManage && (
            <button
              onClick={openAddDeviceModal}
              className="inline-flex items-center gap-2 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-medium rounded-lg cursor-pointer"
            >
              <Plus className="w-4 h-4" />
              添加控制设备
            </button>
          )}
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {filteredDevices.map((d) => {
            const policies = d.policies || []
            const activeCount = policies.filter((p) => p.enabled).length
            return (
              <div
                key={d.id}
                className={`rounded-xl border p-5 flex flex-col justify-between gap-4 transition-colors ${
                  d.enabled
                    ? 'bg-white border-slate-200'
                    : 'bg-slate-50 border-slate-200 opacity-80'
                }`}
              >
                <div className="space-y-3">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-3 min-w-0">
                      <div className="w-10 h-10 rounded-xl bg-slate-100 flex items-center justify-center shrink-0">
                        <DeviceTypeIcon type={d.device_type} />
                      </div>
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <h3 className="font-semibold text-slate-900 truncate">{d.alias}</h3>
                          {!d.enabled && (
                            <span className="px-1.5 py-0.5 rounded text-[11px] font-medium bg-slate-200 text-slate-600 shrink-0">
                              已停用（不受控）
                            </span>
                          )}
                          {d.is_protected && (
                            <span
                              title="已开启防误锁保护"
                              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded text-[11px] font-medium bg-amber-100 text-amber-800 shrink-0"
                            >
                              <ShieldAlert className="w-3 h-3" /> 保护
                            </span>
                          )}
                        </div>
                        <p className="text-xs text-slate-500 font-mono truncate">
                          {d.mac} {d.last_ip ? `· ${d.last_ip}` : ''}
                        </p>
                      </div>
                    </div>
                    <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-xs font-medium bg-sky-50 text-sky-700 border border-sky-200 shrink-0">
                      <RouterIcon className="w-3 h-3" />
                      {d.router_name || `路由 #${d.router_id}`}
                    </span>
                  </div>

                  {/* Policy summary chips */}
                  <div className="flex flex-wrap gap-1.5">
                    {policies.length === 0 ? (
                      <span className="text-xs text-slate-400">尚未配置管控规则</span>
                    ) : (
                      policies.slice(0, 3).map((p) => (
                        <span
                          key={p.id}
                          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs ${
                            !p.enabled
                              ? 'bg-slate-100 text-slate-400 line-through'
                              : p.policy_type === 'block'
                                ? 'bg-rose-50 text-rose-700 border border-rose-200'
                                : 'bg-indigo-50 text-indigo-700 border border-indigo-200'
                          }`}
                        >
                          {p.policy_type === 'block' ? (
                            <Ban className="w-3 h-3" />
                          ) : p.policy_type === 'qos' ? (
                            <Gauge className="w-3 h-3" />
                          ) : (
                            <Timer className="w-3 h-3" />
                          )}
                          {p.name}
                        </span>
                      ))
                    )}
                    {policies.length > 3 && (
                      <span className="text-xs text-slate-400">+{policies.length - 3} 条</span>
                    )}
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t border-slate-100">
                  <span className="text-xs text-slate-500">
                    规则：{d.enabled ? `${activeCount} 生效` : '已停用'} / 共 {policies.length} 条
                  </span>
                  <div className="flex items-center gap-2">
                    {canManage && (
                      <button
                        onClick={() => handleToggleDevice(d)}
                        title={d.enabled ? '点击停用设备（规则失效、设备不受控）' : '点击启用设备（规则实时生效）'}
                        className={`inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium rounded-lg cursor-pointer transition-colors ${
                          d.enabled
                            ? 'bg-emerald-600 hover:bg-emerald-700 text-white'
                            : 'bg-slate-200 hover:bg-slate-300 text-slate-700'
                        }`}
                      >
                        <Power className="w-3.5 h-3.5" />
                        {d.enabled ? '已启用' : '已停用'}
                      </button>
                    )}
                    <Link
                      to={`/audit-logs?device_id=${d.id}`}
                      className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-lg"
                    >
                      动态
                    </Link>
                    <button
                      onClick={() => setActiveDevice(d)}
                      className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium bg-slate-900 hover:bg-slate-800 text-white rounded-lg cursor-pointer"
                    >
                      <Sliders className="w-3.5 h-3.5" />
                      配置规则
                    </button>
                    {canManage && (
                      <button
                        onClick={() => handleDeleteDevice(d)}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50 rounded-lg cursor-pointer"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                        移除
                      </button>
                    )}
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {/* Modal 1: Add Controlled Device (Router -> Pick Client / Manual MAC) */}
      {addModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 overflow-y-auto">
          <div className="w-full max-w-2xl bg-white rounded-2xl shadow-xl border border-slate-200 p-6 my-8">
            <div className="flex items-center justify-between mb-4">
              <h2 className="text-lg font-semibold text-slate-900">添加控制设备（路由 + 设备）</h2>
              <button
                onClick={() => setAddModalOpen(false)}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-600 hover:bg-slate-100 cursor-pointer"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={handleCreateDevice} className="space-y-4">
              {/* Step 1: Select Router */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-sm font-medium text-slate-700 mb-1">
                    1. 选择所属爱快路由器 <span className="text-rose-500">*</span>
                  </label>
                  <select
                    value={targetRouterId}
                    onChange={(e) => {
                      const rid = Number(e.target.value)
                      setTargetRouterId(rid)
                      setDiscoveredClients([])
                      setDiscoverErr('')
                    }}
                    className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm bg-white"
                  >
                    {routers.map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name} ({r.base_url})
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="block text-sm font-medium text-slate-700 mb-1">录入方式</label>
                  <div className="flex rounded-lg border border-slate-300 overflow-hidden text-sm">
                    <button
                      type="button"
                      onClick={() => setAddMode('discover')}
                      className={`flex-1 py-2 font-medium cursor-pointer ${
                        addMode === 'discover'
                          ? 'bg-slate-900 text-white'
                          : 'bg-white text-slate-600 hover:bg-slate-50'
                      }`}
                    >
                      从路由列表选择
                    </button>
                    <button
                      type="button"
                      onClick={() => setAddMode('manual')}
                      className={`flex-1 py-2 font-medium cursor-pointer ${
                        addMode === 'manual'
                          ? 'bg-slate-900 text-white'
                          : 'bg-white text-slate-600 hover:bg-slate-50'
                      }`}
                    >
                      手动输入 MAC
                    </button>
                  </div>
                </div>
              </div>

              {/* Step 2: Discover from Router */}
              {addMode === 'discover' && (
                <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <button
                      type="button"
                      disabled={discovering}
                      onClick={() => handleDiscoverClients(targetRouterId)}
                      className="inline-flex items-center gap-1.5 px-3 py-1.5 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-xs font-medium rounded-lg cursor-pointer"
                    >
                      <RefreshCw className={`w-3.5 h-3.5 ${discovering ? 'animate-spin' : ''}`} />
                      {discovering ? '正在拉取爱快终端...' : '拉取该路由设备列表'}
                    </button>
                    {discoveredClients.length > 0 && (
                      <div className="relative flex-1 max-w-xs">
                        <Search className="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-2" />
                        <input
                          type="text"
                          value={searchKeyword}
                          onChange={(e) => setSearchKeyword(e.target.value)}
                          placeholder="搜索主机名 / IP / MAC..."
                          className="w-full pl-8 pr-3 py-1 text-xs border border-slate-300 bg-white rounded-lg"
                        />
                      </div>
                    )}
                  </div>

                  {discoverErr && (
                    <p className="text-xs text-rose-600 bg-rose-50 border border-rose-200 rounded-lg p-2.5">
                      {discoverErr}（您也可以切换到“手动输入 MAC”直接创建控制设备）
                    </p>
                  )}

                  {filteredDiscovered.length > 0 && (
                    <div className="max-h-48 overflow-y-auto divide-y divide-slate-200 bg-white rounded-lg border border-slate-200">
                      {filteredDiscovered.map((cl) => {
                        const selected = mac === cl.mac
                        return (
                          <button
                            key={cl.mac}
                            type="button"
                            disabled={cl.already_managed}
                            onClick={() => pickDiscoveredClient(cl)}
                            className={`w-full text-left px-3 py-2 flex items-center justify-between gap-2 text-xs transition-colors ${
                              cl.already_managed
                                ? 'bg-slate-50 text-slate-400 cursor-not-allowed'
                                : selected
                                  ? 'bg-emerald-50 text-emerald-900'
                                  : 'hover:bg-slate-50 cursor-pointer'
                            }`}
                          >
                            <div className="min-w-0">
                              <div className="flex items-center gap-1.5">
                                <span
                                  className={`w-2 h-2 rounded-full shrink-0 ${
                                    cl.is_online ? 'bg-emerald-500' : 'bg-slate-300'
                                  }`}
                                />
                                <span className="font-medium truncate">
                                  {cl.comment || cl.hostname || '未命名终端'}
                                </span>
                              </div>
                              <p className="font-mono text-[11px] text-slate-500 mt-0.5">
                                {cl.mac} · {cl.ip_addr || '无 IP'}
                              </p>
                            </div>
                            <span className="shrink-0">
                              {cl.already_managed ? (
                                <span className="text-slate-400">已纳管</span>
                              ) : selected ? (
                                <span className="text-emerald-600 font-semibold">已选中</span>
                              ) : (
                                <span className="text-slate-500">选择</span>
                              )}
                            </span>
                          </button>
                        )
                      })}
                    </div>
                  )}
                </div>
              )}

              {/* Step 3: Device Form Fields */}
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-sm font-medium text-slate-700 mb-1">
                    MAC 地址 <span className="text-rose-500">*</span>
                  </label>
                  <input
                    type="text"
                    required
                    value={mac}
                    onChange={(e) => setMac(e.target.value)}
                    placeholder="AA:BB:CC:DD:EE:FF"
                    className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-slate-700 mb-1">
                    设备备注名称 <span className="text-rose-500">*</span>
                  </label>
                  <input
                    type="text"
                    required
                    value={alias}
                    onChange={(e) => setAlias(e.target.value)}
                    placeholder="例如：小明的 iPad"
                    className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-slate-700 mb-1">设备类型</label>
                  <select
                    value={deviceType}
                    onChange={(e) => setDeviceType(e.target.value)}
                    className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm bg-white"
                  >
                    {DEVICE_TYPES.map((t) => (
                      <option key={t.value} value={t.value}>
                        {t.label}
                      </option>
                    ))}
                  </select>
                </div>
                <div>
                  <label className="block text-sm font-medium text-slate-700 mb-1">IP 地址（可选）</label>
                  <input
                    type="text"
                    value={lastIp}
                    onChange={(e) => setLastIp(e.target.value)}
                    placeholder="192.168.1.100"
                    className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono"
                  />
                </div>
              </div>

              <label className="flex items-center gap-2 text-sm text-slate-700 cursor-pointer">
                <input
                  type="checkbox"
                  checked={isProtected}
                  onChange={(e) => setIsProtected(e.target.checked)}
                  className="rounded border-slate-300 text-emerald-600"
                />
                开启防误锁保护（防止管理员设备被误添加断网规则）
              </label>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setAddModalOpen(false)}
                  className="px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-100 rounded-lg cursor-pointer"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={creatingDevice}
                  className="px-4 py-2 text-sm font-medium bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white rounded-lg cursor-pointer"
                >
                  {creatingDevice ? '创建中...' : '创建控制设备'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Modal 2: Device Policy Configuration */}
      {activeDevice && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 overflow-y-auto">
          <div className="w-full max-w-2xl bg-white rounded-2xl shadow-xl border border-slate-200 p-6 my-8 space-y-5">
            <div className="flex items-start justify-between gap-2">
              <div>
                <h2 className="text-lg font-semibold text-slate-900">
                  设备规则配置：{activeDevice.alias}
                </h2>
                <p className="text-xs text-slate-500 font-mono mt-0.5">
                  所属路由：{activeDevice.router_name || `#${activeDevice.router_id}`} · MAC：
                  {activeDevice.mac}
                </p>
              </div>
              <button
                onClick={() => setActiveDevice(null)}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-600 hover:bg-slate-100 cursor-pointer"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            {/* Existing Policies List */}
            <div className="space-y-2">
              <h3 className="text-sm font-semibold text-slate-800">
                已配置规则 ({activeDevice.policies?.length || 0})
              </h3>
              {!activeDevice.policies || activeDevice.policies.length === 0 ? (
                <p className="text-xs text-slate-400 bg-slate-50 rounded-lg p-4 text-center border border-dashed border-slate-200">
                  该设备暂未配置任何规则，可在下方新增断网或限速规则。
                </p>
              ) : (
                <div className="space-y-2 max-h-60 overflow-y-auto pr-1">
                  {activeDevice.policies.map((p) => {
                    const liveBadge =
                      p.policy_type === 'watch_rest' ? formatWatchRestLiveBadge(p) : null
                    return (
                    <div
                      key={p.id}
                      className="p-3 rounded-xl border border-slate-200 bg-slate-50/70 flex flex-wrap items-center justify-between gap-3"
                    >
                      <div className="space-y-1 min-w-0">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span
                            className={`inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium ${
                              p.policy_type === 'block'
                                ? 'bg-rose-100 text-rose-700'
                                : p.policy_type === 'qos'
                                  ? 'bg-indigo-100 text-indigo-700'
                                  : 'bg-teal-100 text-teal-800'
                            }`}
                          >
                            {p.policy_type === 'block'
                              ? '禁止上网'
                              : p.policy_type === 'qos'
                                ? '带宽限速'
                                : '观影休息'}
                          </span>
                          <span className="text-sm font-medium text-slate-900">{p.name}</span>
                          <span
                            className={`px-2 py-0.5 rounded-full text-[11px] font-medium ${
                              p.sync_status === 'synced'
                                ? 'bg-emerald-100 text-emerald-700'
                                : 'bg-amber-100 text-amber-800'
                            }`}
                          >
                            {p.sync_status === 'synced' ? '已同步爱快' : '待同步/失败'}
                          </span>
                        </div>
                        <p className="text-xs text-slate-500">
                          {formatSchedule(p)}
                          {p.policy_type === 'qos' &&
                            ` · 上传 ${p.upload_kbps} Kbps / 下载 ${p.download_kbps} Kbps`}
                        </p>
                        {liveBadge && (
                          <span
                            className={`inline-block px-2 py-0.5 rounded text-[11px] font-medium ${liveBadge.cls}`}
                          >
                            {liveBadge.text}
                          </span>
                        )}
                        {p.sync_error && (
                          <p className="text-[11px] text-rose-600 truncate max-w-md" title={p.sync_error}>
                            同步异常：{p.sync_error}
                          </p>
                        )}
                      </div>

                      {canManage && (
                        <div className="flex items-center gap-1.5">
                          <button
                            onClick={() => handleTogglePolicy(p)}
                            title={p.enabled ? '点击暂停' : '点击启用'}
                            className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium cursor-pointer ${
                              p.enabled
                                ? 'bg-emerald-600 text-white hover:bg-emerald-700'
                                : 'bg-slate-200 text-slate-600 hover:bg-slate-300'
                            }`}
                          >
                            <Power className="w-3 h-3" />
                            {p.enabled ? '已启用' : '已暂停'}
                          </button>
                          {p.policy_type === 'watch_rest' && (
                            <button
                              onClick={() => handleResetWatchRest(p)}
                              title="重置观看/休息计时并立即恢复"
                              className="p-1.5 rounded-lg bg-sky-100 text-sky-800 hover:bg-sky-200 cursor-pointer"
                            >
                              <RotateCcw className="w-3.5 h-3.5" />
                            </button>
                          )}
                          {p.sync_status !== 'synced' && (
                            <button
                              onClick={() => handleSyncPolicy(p)}
                              title="重试同步到爱快"
                              className="p-1.5 rounded-lg bg-amber-100 text-amber-800 hover:bg-amber-200 cursor-pointer"
                            >
                              <RefreshCw className="w-3.5 h-3.5" />
                            </button>
                          )}
                          <button
                            onClick={() => handleDeletePolicy(p)}
                            title="删除规则"
                            className="p-1.5 rounded-lg text-rose-600 hover:bg-rose-100 cursor-pointer"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      )}
                    </div>
                  )})}
                </div>
              )}
            </div>

            {/* Add New Policy Form */}
            {canManage && (
              <form
                onSubmit={handleCreatePolicy}
                className="border-t border-slate-200 pt-4 space-y-4"
              >
                <h3 className="text-sm font-semibold text-slate-800">新增管控规则</h3>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-slate-700 mb-1">规则类型</label>
                    <div className="flex rounded-lg border border-slate-300 overflow-hidden text-xs">
                      <button
                        type="button"
                        onClick={() => setPolicyType('watch_rest')}
                        className={`flex-1 py-2 font-medium cursor-pointer ${
                          policyType === 'watch_rest'
                            ? 'bg-teal-600 text-white'
                            : 'bg-white text-slate-600'
                        }`}
                      >
                        观影休息（电视）
                      </button>
                      <button
                        type="button"
                        onClick={() => setPolicyType('block')}
                        className={`flex-1 py-2 font-medium cursor-pointer ${
                          policyType === 'block'
                            ? 'bg-rose-600 text-white'
                            : 'bg-white text-slate-600'
                        }`}
                      >
                        时段断网
                      </button>
                      <button
                        type="button"
                        onClick={() => setPolicyType('qos')}
                        className={`flex-1 py-2 font-medium cursor-pointer ${
                          policyType === 'qos'
                            ? 'bg-indigo-600 text-white'
                            : 'bg-white text-slate-600'
                        }`}
                      >
                        流量限速
                      </button>
                    </div>
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-slate-700 mb-1">
                      规则名称（可选）
                    </label>
                    <input
                      type="text"
                      value={policyName}
                      onChange={(e) => setPolicyName(e.target.value)}
                      placeholder={
                        policyType === 'watch_rest'
                          ? '例如：小米电视护眼模式'
                          : policyType === 'block'
                            ? '例如：工作日夜间宵禁'
                            : '例如：晚间学习限速'
                      }
                      className="w-full px-3 py-2 border border-slate-300 rounded-lg text-xs"
                    />
                  </div>
                </div>

                {policyType === 'watch_rest' && (
                  <div className="rounded-xl border border-teal-200 bg-teal-50/40 p-4 space-y-3.5 text-xs">
                    {/* Step 1: 适用日期范围 */}
                    <div className="space-y-2">
                      <label className="block font-semibold text-slate-800">
                        1. 适用日期范围（非适用日期自动禁止使用）
                      </label>
                      <div className="flex flex-wrap gap-2">
                        {[
                          { v: 'holiday', l: '仅节假日' },
                          { v: 'workday', l: '仅工作日' },
                          { v: 'all', l: '每天（工作日+节假日）' },
                          { v: 'custom_range', l: '自定义日期区间' },
                        ].map((opt) => (
                          <button
                            key={opt.v}
                            type="button"
                            onClick={() =>
                              setWrDateScope(opt.v as 'holiday' | 'workday' | 'all' | 'custom_range')
                            }
                            className={`px-3 py-1.5 rounded-lg border font-medium cursor-pointer ${
                              wrDateScope === opt.v
                                ? 'bg-slate-900 text-white border-slate-900'
                                : 'bg-white text-slate-600 border-slate-300'
                            }`}
                          >
                            {opt.l}
                          </button>
                        ))}
                      </div>
                      {wrDateScope === 'custom_range' && (
                        <div className="grid grid-cols-2 gap-3 pt-1">
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">开始日期</label>
                            <input
                              type="date"
                              required
                              value={wrDateStart}
                              onChange={(e) => setWrDateStart(e.target.value)}
                              className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                            />
                          </div>
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">结束日期</label>
                            <input
                              type="date"
                              required
                              value={wrDateEnd}
                              onChange={(e) => setWrDateEnd(e.target.value)}
                              className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                            />
                          </div>
                        </div>
                      )}
                    </div>

                    {/* Step 2: 可用时段 */}
                    <div className="space-y-2 pt-2 border-t border-teal-200/70">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-semibold text-slate-800">2. 可用时间段：</span>
                        <button
                          type="button"
                          onClick={() => setWrAllDay(true)}
                          className={`px-3 py-1 rounded-md border font-medium cursor-pointer ${
                            wrAllDay
                              ? 'bg-teal-600 text-white border-teal-600'
                              : 'bg-white text-slate-600 border-slate-300'
                          }`}
                        >
                          全天可用
                        </button>
                        <button
                          type="button"
                          onClick={() => setWrAllDay(false)}
                          className={`px-3 py-1 rounded-md border font-medium cursor-pointer ${
                            !wrAllDay
                              ? 'bg-teal-600 text-white border-teal-600'
                              : 'bg-white text-slate-600 border-slate-300'
                          }`}
                        >
                          指定时间段
                        </button>
                      </div>
                      {!wrAllDay && (
                        <div className="grid grid-cols-2 gap-3">
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">允许开始时间</label>
                            <input
                              type="time"
                              value={wrStartTime}
                              onChange={(e) => setWrStartTime(e.target.value)}
                              className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                            />
                          </div>
                          <div>
                            <label className="block text-[11px] text-slate-500 mb-1">允许结束时间</label>
                            <input
                              type="time"
                              value={wrEndTime}
                              onChange={(e) => setWrEndTime(e.target.value)}
                              className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                            />
                          </div>
                        </div>
                      )}
                    </div>

                    <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                      <div>
                        <label className="block text-[11px] font-medium text-slate-700 mb-1">
                          单次可观看时长（分钟）
                        </label>
                        <input
                          type="number"
                          min={0}
                          value={watchLimitMin}
                          onChange={(e) => setWatchLimitMin(Number(e.target.value))}
                          className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                        />
                      </div>
                      <div>
                        <label className="block text-[11px] font-medium text-slate-700 mb-1">
                          强制休息 / 清零时长（分钟）
                        </label>
                        <input
                          type="number"
                          min={1}
                          value={restDurationMin}
                          onChange={(e) => setRestDurationMin(Number(e.target.value))}
                          className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                        />
                      </div>
                      <div>
                        <label className="block text-[11px] font-medium text-slate-700 mb-1">
                          活跃观看流量阈值 (KB/s)
                        </label>
                        <input
                          type="number"
                          min={0}
                          value={activeThresholdKBps}
                          onChange={(e) => setActiveThresholdKBps(Number(e.target.value))}
                          className="w-full px-3 py-1.5 border border-slate-300 bg-white rounded-lg font-mono"
                        />
                      </div>
                    </div>
                    <p className="text-[11px] text-teal-800 leading-relaxed">
                      逻辑说明：累计观看满 {watchLimitMin} 分钟后自动断网休息 {restDurationMin}{' '}
                      分钟；中途关机不足 {restDurationMin} 分钟再开将继续累加观看时长，关机达到或超过{' '}
                      {restDurationMin} 分钟再开则观看时长自动清零从头计算。流量阈值用于区分电视播放视频与待机心跳（填 0 表示只要在线即计时）。
                    </p>
                  </div>
                )}

                {policyType === 'qos' && (
                  <div className="space-y-2">
                    <div className="grid grid-cols-2 gap-3">
                      <div>
                        <label className="block text-xs font-medium text-slate-700 mb-1">
                          上传限速 (Kbps)
                        </label>
                        <input
                          type="number"
                          min={0}
                          value={uploadKbps}
                          onChange={(e) => setUploadKbps(Number(e.target.value))}
                          className="w-full px-3 py-1.5 border border-slate-300 rounded-lg text-xs font-mono"
                        />
                      </div>
                      <div>
                        <label className="block text-xs font-medium text-slate-700 mb-1">
                          下载限速 (Kbps)
                        </label>
                        <input
                          type="number"
                          min={0}
                          value={downloadKbps}
                          onChange={(e) => setDownloadKbps(Number(e.target.value))}
                          className="w-full px-3 py-1.5 border border-slate-300 rounded-lg text-xs font-mono"
                        />
                      </div>
                    </div>
                    <div className="flex flex-wrap gap-1.5 text-[11px]">
                      {[
                        { label: '仅聊天 512K', up: 256, down: 512 },
                        { label: '标清视频 2M', up: 1024, down: 2048 },
                        { label: '流畅网课 5M', up: 2048, down: 5120 },
                        { label: '高速 10M', up: 4096, down: 10240 },
                      ].map((preset) => (
                        <button
                          key={preset.label}
                          type="button"
                          onClick={() => {
                            setUploadKbps(preset.up)
                            setDownloadKbps(preset.down)
                          }}
                          className="px-2 py-1 rounded bg-slate-100 hover:bg-slate-200 text-slate-700 cursor-pointer"
                        >
                          {preset.label}
                        </button>
                      ))}
                    </div>
                  </div>
                )}

                {/* Time Schedule Selector (for block / qos rules) */}
                {policyType !== 'watch_rest' && (
                <div className="space-y-2.5">
                  <label className="block text-xs font-medium text-slate-700">生效时间周期</label>
                  <div className="flex gap-2 text-xs">
                    {[
                      { v: 'always', l: '全天生效' },
                      { v: 'weekly', l: '按星期周期' },
                      { v: 'date', l: '指定日期区间' },
                    ].map((opt) => (
                      <button
                        key={opt.v}
                        type="button"
                        onClick={() => {
                          setScheduleType(opt.v as 'always' | 'weekly' | 'date')
                          if (opt.v === 'date') {
                            setStartTime('2026-07-01T00:00')
                            setEndTime('2026-08-31T23:59')
                          } else if (opt.v === 'weekly') {
                            setStartTime('22:00')
                            setEndTime('07:00')
                          }
                        }}
                        className={`px-3 py-1.5 rounded-lg font-medium border cursor-pointer ${
                          scheduleType === opt.v
                            ? 'bg-slate-900 text-white border-slate-900'
                            : 'bg-white text-slate-600 border-slate-300'
                        }`}
                      >
                        {opt.l}
                      </button>
                    ))}
                  </div>

                  {scheduleType === 'weekly' && (
                    <div className="space-y-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        {WEEKDAY_OPTIONS.map((w) => {
                          const active = selectedWeekdays.includes(w.code)
                          return (
                            <button
                              key={w.code}
                              type="button"
                              onClick={() => toggleWeekday(w.code)}
                              className={`w-8 h-8 rounded-lg text-xs font-medium cursor-pointer ${
                                active
                                  ? 'bg-emerald-600 text-white'
                                  : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
                              }`}
                            >
                              {w.label}
                            </button>
                          )
                        })}
                        <button
                          type="button"
                          onClick={() => setSelectedWeekdays(['1', '2', '3', '4', '5'])}
                          className="ml-2 text-xs text-emerald-700 hover:underline cursor-pointer"
                        >
                          工作日
                        </button>
                        <button
                          type="button"
                          onClick={() => setSelectedWeekdays(['6', '7'])}
                          className="text-xs text-emerald-700 hover:underline cursor-pointer"
                        >
                          周末
                        </button>
                        <button
                          type="button"
                          onClick={() => setSelectedWeekdays(['1', '2', '3', '4', '5', '6', '7'])}
                          className="text-xs text-emerald-700 hover:underline cursor-pointer"
                        >
                          每天
                        </button>
                      </div>
                      <div className="grid grid-cols-2 gap-3">
                        <div>
                          <label className="block text-[11px] text-slate-500 mb-1">
                            开始时间（支持跨午夜，如 22:00 - 07:00）
                          </label>
                          <input
                            type="time"
                            value={startTime}
                            onChange={(e) => setStartTime(e.target.value)}
                            className="w-full px-3 py-1.5 border border-slate-300 rounded-lg text-xs font-mono"
                          />
                        </div>
                        <div>
                          <label className="block text-[11px] text-slate-500 mb-1">结束时间</label>
                          <input
                            type="time"
                            value={endTime}
                            onChange={(e) => setEndTime(e.target.value)}
                            className="w-full px-3 py-1.5 border border-slate-300 rounded-lg text-xs font-mono"
                          />
                        </div>
                      </div>
                    </div>
                  )}

                  {scheduleType === 'date' && (
                    <div className="grid grid-cols-2 gap-3">
                      <div>
                        <label className="block text-[11px] text-slate-500 mb-1">开始日期时间</label>
                        <input
                          type="datetime-local"
                          value={startTime}
                          onChange={(e) => setStartTime(e.target.value)}
                          className="w-full px-3 py-1.5 border border-slate-300 rounded-lg text-xs font-mono"
                        />
                      </div>
                      <div>
                        <label className="block text-[11px] text-slate-500 mb-1">结束日期时间</label>
                        <input
                          type="datetime-local"
                          value={endTime}
                          onChange={(e) => setEndTime(e.target.value)}
                          className="w-full px-3 py-1.5 border border-slate-300 rounded-lg text-xs font-mono"
                        />
                      </div>
                    </div>
                  )}
                </div>
                )}

                <div className="flex justify-end gap-2">
                  <button
                    type="submit"
                    disabled={savingPolicy}
                    className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-xs font-medium rounded-lg cursor-pointer"
                  >
                    {savingPolicy ? '正在保存并下发...' : '保存并同步到爱快'}
                  </button>
                </div>
              </form>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
