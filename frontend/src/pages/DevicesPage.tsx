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
  Trash2,
  RefreshCw,
  CheckCircle2,
  AlertCircle,
  Search,
  RotateCcw,
  Pencil,
  ExternalLink,
  X,
  Power,
  Clock,
  Activity,
  Wifi,
  WifiOff,
} from 'lucide-react'
import {
  ActivityLog,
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
  if (!cfg) return '上网控制规则'
  const scopes: string[] = []
  const hasNewFlags = cfg.apply_workday || cfg.apply_holiday || cfg.apply_custom_range
  if (hasNewFlags) {
    if (cfg.apply_workday) scopes.push('工作日')
    if (cfg.apply_holiday) scopes.push('节假日')
    if (cfg.apply_custom_range) scopes.push(`${cfg.date_start || ''}~${cfg.date_end || ''}`)
  } else {
    const scope = cfg.date_scope || (cfg.block_workdays ? 'holiday' : 'all')
    if (scope === 'holiday') scopes.push('节假日')
    else if (scope === 'workday') scopes.push('工作日')
    else if (scope === 'custom_range') scopes.push(`${cfg.date_start || ''}~${cfg.date_end || ''}`)
    else scopes.push('工作日+节假日')
  }

  const modeLabel = cfg.action_mode === 'block' ? '禁止上网' : '允许上网'
  const isAllDay = hasNewFlags || cfg.date_scope ? cfg.all_day : !!cfg.holiday_all_day
  const st = cfg.start_time || cfg.holiday_start || '07:00'
  const et = cfg.end_time || cfg.holiday_end || '21:00'
  const timePart = isAllDay ? `全天${modeLabel}` : `${st}~${et} ${modeLabel}`

  const parts: string[] = [scopes.join(' + '), timePart]
  const cycleOn = cfg.cycle_enabled ?? cfg.watch_limit_min > 0
  if (cycleOn && cfg.watch_limit_min > 0) {
    parts.push(`用 ${cfg.watch_limit_min} 分休 ${cfg.rest_duration_min} 分`)
  }
  return parts.join(' · ')
}

function getLiveStatusTone(state?: string) {
  switch (state) {
    case 'allowed_watching':
    case 'manual_allow':
      return {
        box: 'bg-emerald-50 border-emerald-200 text-emerald-900',
        dot: 'bg-emerald-500 animate-pulse',
        sub: 'text-emerald-700',
      }
    case 'allowed_paused':
      return {
        box: 'bg-amber-50 border-amber-200 text-amber-900',
        dot: 'bg-amber-500',
        sub: 'text-amber-800',
      }
    case 'allowed_idle':
      return {
        box: 'bg-teal-50/70 border-teal-200 text-teal-900',
        dot: 'bg-teal-500',
        sub: 'text-teal-700',
      }
    case 'resting':
    case 'manual_block':
      return {
        box: 'bg-rose-50 border-rose-200 text-rose-900',
        dot: 'bg-rose-500 animate-pulse',
        sub: 'text-rose-700',
      }
    case 'blocked':
      return {
        box: 'bg-rose-50/70 border-rose-200 text-rose-900',
        dot: 'bg-rose-500',
        sub: 'text-rose-700',
      }
    default:
      return {
        box: 'bg-slate-100 border-slate-200 text-slate-700',
        dot: 'bg-slate-400',
        sub: 'text-slate-500',
      }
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

  // Policy Management Modal for a specific Device (统一四段式规则配置，支持新建与编辑)
  const [activeDevice, setActiveDevice] = useState<ManagedDevice | null>(null)
  const [editingPolicy, setEditingPolicy] = useState<ControlPolicy | null>(null)
  const [policyName, setPolicyName] = useState('')
  const [actionMode, setActionMode] = useState<'allow' | 'block'>('allow')
  const [wrApplyWorkday, setWrApplyWorkday] = useState(false)
  const [wrApplyHoliday, setWrApplyHoliday] = useState(true)
  const [wrApplyCustomRange, setWrApplyCustomRange] = useState(false)
  const [wrDateStart, setWrDateStart] = useState('2026-07-01')
  const [wrDateEnd, setWrDateEnd] = useState('2026-08-31')
  const [wrAllDay, setWrAllDay] = useState(false)
  const [wrStartTime, setWrStartTime] = useState('07:00')
  const [wrEndTime, setWrEndTime] = useState('21:00')
  const [cycleEnabled, setCycleEnabled] = useState(false)
  const [watchLimitMin, setWatchLimitMin] = useState(40)
  const [restDurationMin, setRestDurationMin] = useState(15)
  const [activeThresholdKBps, setActiveThresholdKBps] = useState(50)
  const [savingPolicy, setSavingPolicy] = useState(false)

  // Activity Modal (查看单个设备或单条规则的动态，不离开当前页)
  const [activityTarget, setActivityTarget] = useState<{
    title: string
    subtitle: string
    deviceId: number
    policyId?: number
  } | null>(null)
  const [activityCategory, setActivityCategory] = useState<'all' | 'execution' | 'operation'>('all')
  const [activityLogs, setActivityLogs] = useState<ActivityLog[]>([])
  const [loadingActivity, setLoadingActivity] = useState(false)

  const canManage = user.role === 'super_admin' || user.role === 'parent'

  const fetchActivityLogs = async (
    target: { deviceId: number; policyId?: number },
    category: 'all' | 'execution' | 'operation',
  ) => {
    setLoadingActivity(true)
    try {
      const params = new URLSearchParams()
      params.set('device_id', String(target.deviceId))
      params.set('limit', '80')
      if (target.policyId) {
        params.set('target_type', 'policy')
        params.set('target_id', String(target.policyId))
      }
      if (category !== 'all') {
        params.set('category', category)
      }
      const list = await apiRequest<ActivityLog[]>(`/activities?${params.toString()}`)
      setActivityLogs(list || [])
    } catch {
      setActivityLogs([])
    } finally {
      setLoadingActivity(false)
    }
  }

  const openDeviceActivityModal = (d: ManagedDevice) => {
    const target = {
      title: `设备动态：${d.alias}`,
      subtitle: `${d.router_name || `路由 #${d.router_id}`} · ${d.mac}`,
      deviceId: d.id,
    }
    setActivityTarget(target)
    setActivityCategory('all')
    fetchActivityLogs(target, 'all')
  }

  const openPolicyActivityModal = (d: ManagedDevice, p: ControlPolicy) => {
    const target = {
      title: `规则动态：${p.name}`,
      subtitle: `${d.alias} (${d.mac})${p.ikuai_tagname ? ` · ${p.ikuai_tagname}` : ''}`,
      deviceId: d.id,
      policyId: p.id,
    }
    setActivityTarget(target)
    setActivityCategory('all')
    fetchActivityLogs(target, 'all')
  }

  const loadAll = async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const [routerList, deviceList] = await Promise.all([
        apiRequest<RouterConfig[]>('/routers'),
        apiRequest<ManagedDevice[]>('/devices'),
      ])
      setRouters(routerList)
      setDevices(deviceList)
    } catch (err) {
      if (!silent) {
        setMsg({ type: 'err', text: err instanceof Error ? err.message : '加载数据失败' })
      }
    } finally {
      if (!silent) setLoading(false)
    }
  }

  useEffect(() => {
    loadAll()
    const timer = window.setInterval(() => {
      loadAll(true)
    }, 15000)
    return () => window.clearInterval(timer)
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

  const [togglingManualId, setTogglingManualId] = useState<number | null>(null)

  const handleSetManualMode = async (d: ManagedDevice, targetMode: 'allow' | 'block' | 'auto') => {
    // 再次点击当前已激活的手动按钮 -> 恢复按规则运行（auto）
    const nextMode = d.manual_mode === targetMode ? 'auto' : targetMode
    setMsg(null)
    setTogglingManualId(d.id)
    try {
      await apiRequest(`/devices/${d.id}/manual-mode`, {
        method: 'PATCH',
        body: JSON.stringify({ mode: nextMode }),
      })
      setMsg({
        type: 'ok',
        text:
          nextMode === 'allow'
            ? `已手动设置「${d.alias}」为「允许上网」（最高优先级，当前设备规则不执行）`
            : nextMode === 'block'
              ? `已手动设置「${d.alias}」为「禁止上网」（最高优先级，当前设备规则不执行）`
              : `已取消「${d.alias}」的手动覆盖，恢复按管控规则自动执行`,
      })
      await loadAll(true)
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '切换设备上网状态失败' })
    } finally {
      setTogglingManualId(null)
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

  const resetPolicyForm = () => {
    setEditingPolicy(null)
    setPolicyName('')
    setActionMode('allow')
    setWrApplyWorkday(false)
    setWrApplyHoliday(true)
    setWrApplyCustomRange(false)
    setWrDateStart('2026-07-01')
    setWrDateEnd('2026-08-31')
    setWrAllDay(false)
    setWrStartTime('07:00')
    setWrEndTime('21:00')
    setCycleEnabled(false)
    setWatchLimitMin(40)
    setRestDurationMin(15)
    setActiveThresholdKBps(50)
  }

  const startEditPolicy = (p: ControlPolicy) => {
    setEditingPolicy(p)
    const isAutoName = /^(允许上网|禁止上网)(规则|（用\d+分休\d+分）)$/.test(p.name.trim())
    setPolicyName(isAutoName ? '' : p.name)
    const cfg = parseWatchRestConfig(p.extra_config)
    if (cfg) {
      setActionMode(cfg.action_mode === 'block' ? 'block' : 'allow')
      const hasFlags = cfg.apply_workday || cfg.apply_holiday || cfg.apply_custom_range
      if (hasFlags) {
        setWrApplyWorkday(!!cfg.apply_workday)
        setWrApplyHoliday(!!cfg.apply_holiday)
        setWrApplyCustomRange(!!cfg.apply_custom_range)
      } else {
        setWrApplyWorkday(cfg.date_scope === 'workday' || cfg.date_scope === 'all')
        setWrApplyHoliday(cfg.date_scope !== 'workday')
        setWrApplyCustomRange(cfg.date_scope === 'custom_range')
      }
      setWrDateStart(cfg.date_start || '2026-07-01')
      setWrDateEnd(cfg.date_end || '2026-08-31')
      setWrAllDay(!!cfg.all_day)
      setWrStartTime(cfg.start_time || cfg.holiday_start || '07:00')
      setWrEndTime(cfg.end_time || cfg.holiday_end || '21:00')
      const cycleOn = cfg.cycle_enabled ?? cfg.watch_limit_min > 0
      setCycleEnabled(cycleOn)
      setWatchLimitMin(cfg.watch_limit_min > 0 ? cfg.watch_limit_min : 40)
      setRestDurationMin(cfg.rest_duration_min > 0 ? cfg.rest_duration_min : 15)
      setActiveThresholdKBps(
        cycleOn
          ? (cfg.active_threshold_kbps ?? 50)
          : cfg.active_threshold_kbps > 0
            ? cfg.active_threshold_kbps
            : 50,
      )
    }
  }

  const openCreatePolicyModal = (d: ManagedDevice) => {
    resetPolicyForm()
    setActiveDevice(d)
  }

  const openEditPolicyModal = (d: ManagedDevice, p: ControlPolicy) => {
    startEditPolicy(p)
    setActiveDevice(d)
  }

  const closePolicyModal = () => {
    setActiveDevice(null)
    resetPolicyForm()
  }

  const handleSavePolicy = async (e: FormEvent) => {
    e.preventDefault()
    if (!activeDevice) return
    setMsg(null)
    setSavingPolicy(true)
    const payload = {
      name: policyName,
      policy_type: 'watch_rest',
      enabled: true,
      watch_rest_config: {
        action_mode: actionMode,
        apply_workday: wrApplyWorkday,
        apply_holiday: wrApplyHoliday,
        apply_custom_range: wrApplyCustomRange,
        date_start: wrApplyCustomRange ? wrDateStart : '',
        date_end: wrApplyCustomRange ? wrDateEnd : '',
        all_day: wrAllDay,
        start_time: wrStartTime,
        end_time: wrEndTime,
        cycle_enabled: cycleEnabled,
        watch_limit_min: cycleEnabled ? Number(watchLimitMin) : 0,
        rest_duration_min: cycleEnabled ? Number(restDurationMin) : 15,
        active_threshold_kbps: cycleEnabled ? Number(activeThresholdKBps) : 0,
      },
    }
    try {
      const saved = editingPolicy
        ? await apiRequest<ControlPolicy>(
            `/devices/${activeDevice.id}/policies/${editingPolicy.id}`,
            { method: 'PUT', body: JSON.stringify(payload) },
          )
        : await apiRequest<ControlPolicy>(`/devices/${activeDevice.id}/policies`, {
            method: 'POST',
            body: JSON.stringify(payload),
          })
      const wasEditing = !!editingPolicy
      closePolicyModal()
      if (saved.sync_status === 'synced') {
        setMsg({
          type: 'ok',
          text: wasEditing
            ? `规则「${saved.name}」已更新并重新同步`
            : `规则「${saved.name}」已保存并同步`,
        })
      } else {
        setMsg({
          type: 'err',
          text: `规则已保存到本地，但同步失败：${saved.sync_error || '请检查路由连通性后重试同步'}`,
        })
      }
      await loadAll()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '保存规则失败' })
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
      setMsg({ type: 'ok', text: `已重置规则「${p.name}」的使用与休息计时` })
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
            基于「路由器 + 设备」维度：从指定爱快路由选择终端创建控制设备，配置允许/禁止上网时段、可选计时循环与最高优先级手动控制。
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
        <div className="space-y-5">
          {filteredDevices.map((d) => {
            const policies = d.policies || []
            const activeCount = policies.filter((p) => p.enabled).length
            return (
              <div
                key={d.id}
                className={`rounded-2xl border p-5 space-y-4 transition-colors ${
                  d.enabled
                    ? 'bg-white border-slate-200'
                    : 'bg-slate-50 border-slate-200 opacity-85'
                }`}
              >
                {/* Device Header Bar */}
                <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-slate-100">
                  <div className="flex items-center gap-3 min-w-0">
                    <div className="w-11 h-11 rounded-xl bg-slate-100 flex items-center justify-center shrink-0">
                      <DeviceTypeIcon type={d.device_type} />
                    </div>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <h3 className="text-base font-semibold text-slate-900 truncate">{d.alias}</h3>
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-medium bg-sky-50 text-sky-700 border border-sky-200 shrink-0">
                          <RouterIcon className="w-3 h-3" />
                          {d.router_name || `路由 #${d.router_id}`}
                        </span>
                        {!d.enabled && (
                          <span className="px-2 py-0.5 rounded text-xs font-medium bg-slate-200 text-slate-600 shrink-0">
                            已停用（不受控）
                          </span>
                        )}
                        {d.is_protected && (
                          <span
                            title="已开启防误锁保护"
                            className="inline-flex items-center gap-0.5 px-2 py-0.5 rounded text-xs font-medium bg-amber-100 text-amber-800 shrink-0"
                          >
                            <ShieldAlert className="w-3 h-3" /> 保护
                          </span>
                        )}
                      </div>
                      <p className="text-xs text-slate-500 font-mono mt-0.5 truncate">
                        {d.mac} {d.last_ip ? `· ${d.last_ip}` : ''} · 规则：
                        {d.enabled ? `${activeCount} 生效` : '已停用'} / 共 {policies.length} 条
                      </p>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    {canManage && (
                      <>
                        <div className="inline-flex rounded-lg border border-slate-200 overflow-hidden bg-white">
                          <button
                            type="button"
                            disabled={togglingManualId === d.id}
                            onClick={() => handleSetManualMode(d, 'allow')}
                            title={
                              d.manual_mode === 'allow'
                                ? '当前已强制允许上网（点击恢复按规则运行）'
                                : '最高优先级：立即允许该设备上网，挂起所有规则'
                            }
                            className={`inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium transition-colors cursor-pointer disabled:opacity-50 ${
                              d.manual_mode === 'allow'
                                ? 'bg-emerald-600 text-white'
                                : 'text-emerald-700 hover:bg-emerald-50'
                            }`}
                          >
                            <Wifi className="w-3.5 h-3.5" />
                            允许上网
                          </button>
                          <div className="w-px bg-slate-200" />
                          <button
                            type="button"
                            disabled={togglingManualId === d.id}
                            onClick={() => handleSetManualMode(d, 'block')}
                            title={
                              d.manual_mode === 'block'
                                ? '当前已强制禁止上网（点击恢复按规则运行）'
                                : '最高优先级：立即禁止该设备上网，挂起所有规则'
                            }
                            className={`inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium transition-colors cursor-pointer disabled:opacity-50 ${
                              d.manual_mode === 'block'
                                ? 'bg-rose-600 text-white'
                                : 'text-rose-700 hover:bg-rose-50'
                            }`}
                          >
                            <WifiOff className="w-3.5 h-3.5" />
                            禁止上网
                          </button>
                        </div>

                        <button
                          onClick={() => handleToggleDevice(d)}
                          title={
                            d.enabled
                              ? '点击停用设备（规则失效、设备不受控）'
                              : '点击启用设备（规则实时生效）'
                          }
                          className={`inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg cursor-pointer transition-colors ${
                            d.enabled
                              ? 'bg-emerald-600 hover:bg-emerald-700 text-white'
                              : 'bg-slate-200 hover:bg-slate-300 text-slate-700'
                          }`}
                        >
                          <Power className="w-3.5 h-3.5" />
                          {d.enabled ? '已启用' : '已停用'}
                        </button>
                      </>
                    )}
                    <button
                      type="button"
                      onClick={() => openDeviceActivityModal(d)}
                      className="inline-flex items-center gap-1 px-3 py-1.5 text-xs font-medium bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-lg cursor-pointer"
                    >
                      <Activity className="w-3.5 h-3.5" />
                      动态
                    </button>
                    {canManage && (
                      <button
                        onClick={() => openCreatePolicyModal(d)}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium bg-slate-900 hover:bg-slate-800 text-white rounded-lg cursor-pointer"
                      >
                        <Plus className="w-3.5 h-3.5" />
                        新增规则
                      </button>
                    )}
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

                {/* 手动覆盖最高优先级横幅 */}
                {(d.manual_mode === 'allow' || d.manual_mode === 'block') && (
                  <div
                    className={`rounded-xl border px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs font-medium ${
                      d.manual_mode === 'allow'
                        ? 'bg-emerald-50 border-emerald-200 text-emerald-800'
                        : 'bg-rose-50 border-rose-200 text-rose-800'
                    }`}
                  >
                    <div className="flex items-center gap-2">
                      {d.manual_mode === 'allow' ? (
                        <Wifi className="w-4 h-4 shrink-0" />
                      ) : (
                        <WifiOff className="w-4 h-4 shrink-0" />
                      )}
                      <span>
                        {d.manual_mode === 'allow'
                          ? '当前处于手动「允许上网」模式（最高优先级），下方所有管控规则暂不执行。'
                          : '当前处于手动「禁止上网」模式（最高优先级），已强制断网，下方所有管控规则暂不执行。'}
                      </span>
                    </div>
                    {canManage && (
                      <button
                        type="button"
                        disabled={togglingManualId === d.id}
                        onClick={() => handleSetManualMode(d, 'auto')}
                        className="px-2.5 py-1 rounded-lg bg-white border border-slate-200 text-slate-700 hover:bg-slate-100 cursor-pointer shrink-0"
                      >
                        恢复按规则执行
                      </button>
                    )}
                  </div>
                )}

                {/* Rule Cards Grid (点击卡片即可弹出修改框) */}
                {policies.length === 0 ? (
                  <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/70 p-5 flex flex-wrap items-center justify-between gap-3">
                    <span className="text-sm text-slate-500">该设备暂未配置任何管控规则</span>
                    {canManage && (
                      <button
                        onClick={() => openCreatePolicyModal(d)}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg cursor-pointer"
                      >
                        <Plus className="w-3.5 h-3.5" />
                        添加第一条规则
                      </button>
                    )}
                  </div>
                ) : (
                  <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                    {policies.map((p) => {
                      const isBlockMode =
                        p.policy_type === 'block' ||
                        parseWatchRestConfig(p.extra_config)?.action_mode === 'block'
                      const tone = getLiveStatusTone(p.live_status?.current_state)
                      return (
                        <div
                          key={p.id}
                          onClick={() => {
                            if (canManage) openEditPolicyModal(d, p)
                          }}
                          title={canManage ? '点击卡片编辑此规则' : undefined}
                          className={`group rounded-xl border p-4 flex flex-col justify-between gap-3 transition-all ${
                            !p.enabled
                              ? 'bg-slate-50 border-slate-200 opacity-75'
                              : 'bg-slate-50/70 border-slate-200 hover:border-emerald-400 hover:shadow-xs'
                          } ${canManage ? 'cursor-pointer' : ''}`}
                        >
                          <div className="space-y-2.5">
                            <div className="flex items-start justify-between gap-2">
                              <div className="flex items-center gap-2 flex-wrap min-w-0">
                                <span
                                  className={`inline-flex items-center px-2 py-0.5 rounded text-xs font-medium shrink-0 ${
                                    isBlockMode
                                      ? 'bg-rose-100 text-rose-700'
                                      : 'bg-teal-100 text-teal-800'
                                  }`}
                                >
                                  {isBlockMode ? '禁止上网' : '允许上网'}
                                </span>
                                <span className="text-sm font-semibold text-slate-900 truncate">
                                  {p.name.replace(/^(允许上网|禁止上网)（用\d+分休\d+分）$/, '$1规则')}
                                </span>
                              </div>
                              <div className="flex items-center gap-1.5 shrink-0">
                                {p.sync_status !== 'synced' && (
                                  <span
                                    className={`px-2 py-0.5 rounded-full text-xs font-medium ${
                                      p.sync_status === 'failed'
                                        ? 'bg-rose-100 text-rose-700'
                                        : 'bg-amber-100 text-amber-800'
                                    }`}
                                  >
                                    {p.sync_status === 'failed' ? '同步失败' : '待同步'}
                                  </span>
                                )}
                                {p.ikuai_tagname && d.router_base_url && (
                                  <a
                                    href={`${d.router_base_url}/#/macAccessControl`}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    onClick={(e) => e.stopPropagation()}
                                    title={
                                      p.sync_status === 'synced'
                                        ? `已同步 · 点击前往路由后台查看规则 ${p.ikuai_tagname}`
                                        : `点击前往路由后台查看规则 ${p.ikuai_tagname}`
                                    }
                                    className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded text-xs font-mono bg-sky-50 text-sky-700 border border-sky-200 hover:bg-sky-100 transition-colors"
                                  >
                                    {p.sync_status === 'synced' && (
                                      <span className="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0" />
                                    )}
                                    {p.ikuai_tagname}
                                    <ExternalLink className="w-3 h-3" />
                                  </a>
                                )}
                              </div>
                            </div>

                            <p className="text-xs text-slate-600 leading-relaxed">
                              {formatSchedule(p)}
                            </p>

                            {/* 实时状态与下一步操作倒计时面板 */}
                            {p.live_status && (
                              <div
                                className={`rounded-lg border px-3 py-2 space-y-1 text-xs ${tone.box}`}
                              >
                                <div className="flex items-center gap-2 font-medium">
                                  <span
                                    className={`w-2 h-2 rounded-full shrink-0 ${tone.dot}`}
                                  />
                                  <span>{p.live_status.current_label}</span>
                                </div>
                                {p.live_status.next_action_label && (
                                  <div className={`flex items-center gap-1.5 ${tone.sub}`}>
                                    <Clock className="w-3.5 h-3.5 shrink-0 opacity-80" />
                                    <span>{p.live_status.next_action_label}</span>
                                  </div>
                                )}
                              </div>
                            )}

                            {p.sync_error && (
                              <p
                                className="text-xs text-rose-600 truncate"
                                title={p.sync_error}
                              >
                                同步异常：{p.sync_error}
                              </p>
                            )}
                          </div>

                          {canManage && (
                            <div
                              className="flex flex-wrap items-center justify-between gap-2 pt-2.5 border-t border-slate-200/70"
                              onClick={(e) => e.stopPropagation()}
                            >
                              <button
                                type="button"
                                onClick={() => handleTogglePolicy(p)}
                                title={p.enabled ? '点击暂停规则' : '点击启用规则'}
                                className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium cursor-pointer ${
                                  p.enabled
                                    ? 'bg-emerald-600 text-white hover:bg-emerald-700'
                                    : 'bg-slate-200 text-slate-600 hover:bg-slate-300'
                                }`}
                              >
                                <Power className="w-3 h-3" />
                                {p.enabled ? '已启用' : '已暂停'}
                              </button>

                              <div className="flex items-center gap-1.5">
                                <button
                                  type="button"
                                  onClick={() => openPolicyActivityModal(d, p)}
                                  title="查看此规则的执行与操作动态"
                                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium bg-white border border-slate-200 text-slate-700 hover:bg-slate-100 cursor-pointer"
                                >
                                  <Activity className="w-3 h-3" />
                                  动态
                                </button>
                                <button
                                  type="button"
                                  onClick={() => openEditPolicyModal(d, p)}
                                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-medium bg-white border border-slate-200 text-slate-700 hover:bg-slate-100 cursor-pointer"
                                >
                                  <Pencil className="w-3 h-3" />
                                  编辑
                                </button>
                                {p.policy_type === 'watch_rest' && (
                                  <button
                                    type="button"
                                    onClick={() => handleResetWatchRest(p)}
                                    title="重置使用/休息计时并立即恢复"
                                    className="p-1.5 rounded-lg bg-sky-100 text-sky-800 hover:bg-sky-200 cursor-pointer"
                                  >
                                    <RotateCcw className="w-3.5 h-3.5" />
                                  </button>
                                )}
                                {p.sync_status !== 'synced' && (
                                  <button
                                    type="button"
                                    onClick={() => handleSyncPolicy(p)}
                                    title="重试同步"
                                    className="p-1.5 rounded-lg bg-amber-100 text-amber-800 hover:bg-amber-200 cursor-pointer"
                                  >
                                    <RefreshCw className="w-3.5 h-3.5" />
                                  </button>
                                )}
                                <button
                                  type="button"
                                  onClick={() => handleDeletePolicy(p)}
                                  title="删除规则"
                                  className="p-1.5 rounded-lg text-rose-600 hover:bg-rose-100 cursor-pointer"
                                >
                                  <Trash2 className="w-3.5 h-3.5" />
                                </button>
                              </div>
                            </div>
                          )}
                        </div>
                      )
                    })}
                  </div>
                )}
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

      {/* Modal 2: Dedicated Add / Edit Policy Modal */}
      {activeDevice && canManage && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 overflow-y-auto">
          <div className="w-full max-w-2xl bg-white rounded-2xl shadow-xl border border-slate-200 p-6 my-8 space-y-5">
            <div className="flex items-start justify-between gap-2 pb-3 border-b border-slate-200">
              <div>
                <h2 className="text-lg font-semibold text-slate-900">
                  {editingPolicy ? `修改管控规则：${editingPolicy.name}` : '新增管控规则'}
                </h2>
                <p className="text-xs text-slate-500 font-mono mt-1">
                  目标设备：{activeDevice.alias} · 所属路由：
                  {activeDevice.router_name || `#${activeDevice.router_id}`} · MAC：
                  {activeDevice.mac}
                </p>
              </div>
              <button
                type="button"
                onClick={closePolicyModal}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-600 hover:bg-slate-100 cursor-pointer"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={handleSavePolicy} className="space-y-4">

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div>
                    <label className="block text-sm font-medium text-slate-700 mb-1.5">控制模式</label>
                    <div className="flex rounded-lg border border-slate-300 overflow-hidden text-sm">
                      <button
                        type="button"
                        onClick={() => {
                          setActionMode('allow')
                          setWrStartTime('07:00')
                          setWrEndTime('21:00')
                        }}
                        className={`flex-1 py-2 px-2 font-medium cursor-pointer ${
                          actionMode === 'allow'
                            ? 'bg-teal-600 text-white'
                            : 'bg-white text-slate-600 hover:bg-slate-50'
                        }`}
                      >
                        允许上网（默认断网）
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setActionMode('block')
                          setWrStartTime('22:00')
                          setWrEndTime('07:00')
                        }}
                        className={`flex-1 py-2 px-2 font-medium cursor-pointer ${
                          actionMode === 'block'
                            ? 'bg-rose-600 text-white'
                            : 'bg-white text-slate-600 hover:bg-slate-50'
                        }`}
                      >
                        禁止上网（默认有网）
                      </button>
                    </div>
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-slate-700 mb-1.5">
                      规则名称（可选）
                    </label>
                    <input
                      type="text"
                      value={policyName}
                      onChange={(e) => setPolicyName(e.target.value)}
                      placeholder={`留空自动生成：${actionMode === 'allow' ? '允许上网规则' : '禁止上网规则'}`}
                      className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm"
                    />
                  </div>
                </div>

                <div
                  className={`rounded-xl border p-4 space-y-4 text-sm ${
                    actionMode === 'allow'
                      ? 'border-teal-200 bg-teal-50/40'
                      : 'border-rose-200 bg-rose-50/40'
                  }`}
                >
                  <p className="text-xs text-slate-600 leading-relaxed">
                    {actionMode === 'allow'
                      ? '当前为「允许上网模式」：设备默认保持断网，仅在下方勾选的日期与时段内允许上网。'
                      : '当前为「禁止上网模式」：设备默认保持有网，仅在下方勾选的日期与时段内禁止上网（支持跨午夜如 22:00 ~ 07:00）。'}
                  </p>

                  {/* 1. 日期范围 */}
                  <div className="space-y-2.5 pt-2 border-t border-slate-200/70">
                    <label className="block text-sm font-semibold text-slate-800">
                      1. 适用日期（可多选，自动对接中国法定节假日与调休表）
                    </label>
                    <div className="flex flex-wrap items-center gap-5">
                      <label className="inline-flex items-center gap-2 text-sm font-medium text-slate-700 cursor-pointer select-none">
                        <input
                          type="checkbox"
                          checked={wrApplyWorkday}
                          onChange={(e) => setWrApplyWorkday(e.target.checked)}
                          className="w-4 h-4 rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                        />
                        工作日
                      </label>
                      <label className="inline-flex items-center gap-2 text-sm font-medium text-slate-700 cursor-pointer select-none">
                        <input
                          type="checkbox"
                          checked={wrApplyHoliday}
                          onChange={(e) => setWrApplyHoliday(e.target.checked)}
                          className="w-4 h-4 rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                        />
                        节假日
                      </label>
                      <label className="inline-flex items-center gap-2 text-sm font-medium text-slate-700 cursor-pointer select-none">
                        <input
                          type="checkbox"
                          checked={wrApplyCustomRange}
                          onChange={(e) => setWrApplyCustomRange(e.target.checked)}
                          className="w-4 h-4 rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                        />
                        自定义日期区间
                      </label>
                    </div>
                    {wrApplyCustomRange && (
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
                        <div>
                          <label className="block text-sm text-slate-600 mb-1">开始日期</label>
                          <input
                            type="date"
                            required
                            value={wrDateStart}
                            onChange={(e) => setWrDateStart(e.target.value)}
                            className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                          />
                        </div>
                        <div>
                          <label className="block text-sm text-slate-600 mb-1">结束日期</label>
                          <input
                            type="date"
                            required
                            value={wrDateEnd}
                            onChange={(e) => setWrDateEnd(e.target.value)}
                            className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                          />
                        </div>
                      </div>
                    )}
                  </div>

                  {/* 2. 当天时段 */}
                  <div className="space-y-2.5 pt-2.5 border-t border-slate-200/70">
                    <div className="flex flex-wrap items-center gap-2.5">
                      <span className="text-sm font-semibold text-slate-800">
                        2. {actionMode === 'allow' ? '允许上网时段' : '禁止上网时段'}：
                      </span>
                      <button
                        type="button"
                        onClick={() => setWrAllDay(true)}
                        className={`px-3.5 py-1.5 rounded-lg border text-sm font-medium cursor-pointer ${
                          wrAllDay
                            ? 'bg-slate-900 text-white border-slate-900'
                            : 'bg-white text-slate-600 border-slate-300 hover:bg-slate-50'
                        }`}
                      >
                        全天
                      </button>
                      <button
                        type="button"
                        onClick={() => setWrAllDay(false)}
                        className={`px-3.5 py-1.5 rounded-lg border text-sm font-medium cursor-pointer ${
                          !wrAllDay
                            ? 'bg-slate-900 text-white border-slate-900'
                            : 'bg-white text-slate-600 border-slate-300 hover:bg-slate-50'
                        }`}
                      >
                        指定时间段
                      </button>
                    </div>
                    {!wrAllDay && (
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                        <div>
                          <label className="block text-sm text-slate-600 mb-1">开始时间</label>
                          <input
                            type="time"
                            value={wrStartTime}
                            onChange={(e) => setWrStartTime(e.target.value)}
                            className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                          />
                        </div>
                        <div>
                          <label className="block text-sm text-slate-600 mb-1">结束时间</label>
                          <input
                            type="time"
                            value={wrEndTime}
                            onChange={(e) => setWrEndTime(e.target.value)}
                            className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                          />
                        </div>
                      </div>
                    )}
                  </div>

                  {/* 3. 使用计时循环（默认关闭，按需开启） */}
                  <div className="space-y-3 pt-2.5 border-t border-slate-200/70">
                    <label className="inline-flex items-center gap-2 text-sm font-semibold text-slate-800 cursor-pointer select-none">
                      <input
                        type="checkbox"
                        checked={cycleEnabled}
                        onChange={(e) => setCycleEnabled(e.target.checked)}
                        className="w-4 h-4 rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                      />
                      3. 开启使用计时循环（可选，允许上网期间自动执行「用满休息」）
                    </label>

                    {cycleEnabled && (
                      <>
                        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                          <div>
                            <label className="block text-sm font-medium text-slate-700 mb-1">
                              单次可用时长（分钟）
                            </label>
                            <input
                              type="number"
                              min={1}
                              value={watchLimitMin}
                              onChange={(e) => setWatchLimitMin(Number(e.target.value))}
                              className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                            />
                          </div>
                          <div>
                            <label className="block text-sm font-medium text-slate-700 mb-1">
                              强制休息 / 清零（分钟）
                            </label>
                            <input
                              type="number"
                              min={1}
                              value={restDurationMin}
                              onChange={(e) => setRestDurationMin(Number(e.target.value))}
                              className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                            />
                          </div>
                          <div>
                            <label className="block text-sm font-medium text-slate-700 mb-1">
                              活跃流量阈值 (KB/s)
                            </label>
                            <input
                              type="number"
                              min={0}
                              value={activeThresholdKBps}
                              onChange={(e) => setActiveThresholdKBps(Number(e.target.value))}
                              className="w-full px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
                            />
                          </div>
                        </div>
                        <p className="text-xs text-slate-600 leading-relaxed">
                          累计活跃使用满 {watchLimitMin} 分钟后自动断网休息 {restDurationMin}{' '}
                          分钟；中途离线不足 {restDurationMin} 分钟继续累加，离线满 {restDurationMin}{' '}
                          分钟则从头重新计时。流量阈值用于区分活跃使用与待机心跳（填 0 表示只要在线即计时）。
                        </p>
                      </>
                    )}
                  </div>
                  {/* 4. 爱快 4.0 配置与触发原理实时预览 */}
                  <div className="rounded-lg border border-sky-200 bg-sky-50 p-3.5 space-y-1.5 text-xs text-slate-700 leading-relaxed">
                    <p className="text-sm font-semibold text-sky-700">
                      爱快 4.0 配置与触发原理预览
                    </p>
                    <p>
                      • <strong>爱快侧配置</strong>：将在所属爱快路由的{' '}
                      <strong>安全设置 → MAC 访问控制</strong>（黑名单模式）中创建 1 条专属托管规则（名称{' '}
                      <span className="font-mono">
                        ig_{activeDevice.mac.replace(/:/g, '').toLowerCase().slice(-6)}_&lt;ID&gt;
                      </span>
                      ，绑定 MAC <span className="font-mono">{activeDevice.mac}</span>）。
                    </p>
                    <p>
                      • <strong>自动触发方式</strong>：助手每 15 秒结合中国法定节假日/调休表动态切换该爱快规则的
                      <strong> 启用（断网） / 停用（放行）</strong> 状态：
                      {actionMode === 'allow' ? (
                        <>
                          仅在{' '}
                          <strong>
                            {[
                              wrApplyWorkday && '工作日',
                              wrApplyHoliday && '节假日',
                              wrApplyCustomRange && `${wrDateStart}~${wrDateEnd}`,
                            ]
                              .filter(Boolean)
                              .join(' / ') || '未勾选日期'}
                          </strong>{' '}
                          的 <strong>{wrAllDay ? '全天' : `${wrStartTime}~${wrEndTime}`}</strong>{' '}
                          自动<strong>停用</strong>该爱快 MAC 规则（允许上网），其余时间自动<strong>启用</strong>（断网）。
                        </>
                      ) : (
                        <>
                          在{' '}
                          <strong>
                            {[
                              wrApplyWorkday && '工作日',
                              wrApplyHoliday && '节假日',
                              wrApplyCustomRange && `${wrDateStart}~${wrDateEnd}`,
                            ]
                              .filter(Boolean)
                              .join(' / ') || '未勾选日期'}
                          </strong>{' '}
                          的 <strong>{wrAllDay ? '全天' : `${wrStartTime}~${wrEndTime}`}</strong>{' '}
                          自动<strong>启用</strong>该爱快 MAC 规则（禁止上网），其余时间自动<strong>停用</strong>（正常上网）。
                        </>
                      )}
                    </p>
                    {cycleEnabled && (
                      <p>
                        • <strong>计时循环触发</strong>：允许上网期间监测设备流量（
                        {activeThresholdKBps > 0 ? `≥ ${activeThresholdKBps} KB/s 视为活跃` : '在线即计时'}
                        ），累计满 <strong>{watchLimitMin} 分钟</strong>后自动启用爱快 MAC 规则断网休息{' '}
                        <strong>{restDurationMin} 分钟</strong>，休满自动停用恢复；中途离线不足{' '}
                        {restDurationMin} 分钟继续累加，满 {restDurationMin} 分钟则清零重计。
                      </p>
                    )}
                    <p>
                      • <strong>逆向清理保障</strong>：停用设备或删除规则时，会自动停用或删除爱快上的这条{' '}
                      <span className="font-mono">ig_*</span> 规则，不影响爱快原有配置。
                    </p>
                  </div>
                </div>

                <div className="flex justify-end gap-2.5 pt-1">
                  <button
                    type="button"
                    onClick={closePolicyModal}
                    className="px-4 py-2 text-slate-600 hover:bg-slate-100 text-sm font-medium rounded-lg cursor-pointer"
                  >
                    取消
                  </button>
                  <button
                    type="submit"
                    disabled={savingPolicy}
                    className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg cursor-pointer"
                  >
                    {savingPolicy
                      ? '正在保存并同步...'
                      : editingPolicy
                        ? '保存修改并同步'
                        : '保存并同步'}
                  </button>
                </div>
              </form>
          </div>
        </div>
      )}

      {/* Modal 3: Scoped Activity Modal (设备动态 / 规则动态弹窗，不跳转页面) */}
      {activityTarget && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 overflow-y-auto"
          onClick={() => setActivityTarget(null)}
        >
          <div
            className="w-full max-w-2xl bg-white rounded-2xl shadow-xl border border-slate-200 p-6 my-8 space-y-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-2 pb-3 border-b border-slate-200">
              <div>
                <h2 className="text-lg font-semibold text-slate-900">{activityTarget.title}</h2>
                <p className="text-xs text-slate-500 font-mono mt-0.5">{activityTarget.subtitle}</p>
              </div>
              <button
                type="button"
                onClick={() => setActivityTarget(null)}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-600 hover:bg-slate-100 cursor-pointer"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-xs">
                {[
                  { key: 'all' as const, label: '全部动态' },
                  { key: 'execution' as const, label: '规则执行' },
                  { key: 'operation' as const, label: '后台操作' },
                ].map((tab) => (
                  <button
                    key={tab.key}
                    type="button"
                    onClick={() => {
                      setActivityCategory(tab.key)
                      fetchActivityLogs(activityTarget, tab.key)
                    }}
                    className={`px-3 py-1 rounded-md font-medium transition-colors cursor-pointer ${
                      activityCategory === tab.key
                        ? 'bg-emerald-600 text-white'
                        : 'text-slate-600 hover:text-slate-900'
                    }`}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>
              <button
                type="button"
                disabled={loadingActivity}
                onClick={() => fetchActivityLogs(activityTarget, activityCategory)}
                className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium bg-slate-100 hover:bg-slate-200 text-slate-700 cursor-pointer"
              >
                <RefreshCw className={`w-3.5 h-3.5 ${loadingActivity ? 'animate-spin' : ''}`} />
                刷新
              </button>
            </div>

            <div className="max-h-[60vh] overflow-y-auto divide-y divide-slate-100 border border-slate-200 rounded-xl">
              {loadingActivity ? (
                <div className="p-8 text-center text-sm text-slate-500">正在加载动态...</div>
              ) : activityLogs.length === 0 ? (
                <div className="p-8 text-center text-sm text-slate-400">暂无相关行为动态记录</div>
              ) : (
                activityLogs.map((log) => (
                  <div key={log.id} className="p-3.5 space-y-1.5 text-sm">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span
                          className={`px-2 py-0.5 rounded text-xs font-medium ${
                            log.category === 'execution'
                              ? 'bg-sky-50 text-sky-700 border border-sky-200'
                              : 'bg-slate-100 text-slate-700'
                          }`}
                        >
                          {log.category === 'execution' ? '规则执行' : '后台操作'}
                        </span>
                        <span className="text-xs font-mono text-slate-500">{log.action}</span>
                        {log.username && (
                          <span className="text-xs text-slate-400">by {log.username}</span>
                        )}
                      </div>
                      <span className="text-xs font-mono text-slate-400">
                        {new Date(log.created_at).toLocaleString()}
                      </span>
                    </div>
                    <p className="text-sm text-slate-800">{log.detail}</p>
                    {log.next_trigger_desc && (
                      <p className="text-xs text-emerald-700 flex items-center gap-1">
                        <Clock className="w-3.5 h-3.5 shrink-0" />
                        <span>{log.next_trigger_desc}</span>
                      </p>
                    )}
                  </div>
                ))
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
