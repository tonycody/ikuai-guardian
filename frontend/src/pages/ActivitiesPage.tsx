import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Activity, Clock, Download, RefreshCw, Search, Trash2, Wrench, Zap } from 'lucide-react'
import { ActivityLog, apiRequest, ManagedDevice, UserInfo } from '../lib/api'

const ACTION_LABELS: Record<string, { label: string; cls: string }> = {
  'rule.rest_start': { label: '触发强制休息', cls: 'bg-rose-100 text-rose-700' },
  'rule.rest_end': { label: '休息结束放行', cls: 'bg-emerald-100 text-emerald-700' },
  'rule.block_window': { label: '非允许时段断网', cls: 'bg-slate-200 text-slate-700' },
  'rule.allow_window': { label: '允许时段放行', cls: 'bg-emerald-100 text-emerald-700' },
  'rule.watch_reset': { label: '关机超时清零', cls: 'bg-sky-100 text-sky-700' },
  'notify.before_block': { label: '即将断网语音提醒', cls: 'bg-amber-100 text-amber-800' },
  'notify.on_block': { label: '断网语音提醒', cls: 'bg-rose-100 text-rose-700' },
  'notify.before_unblock': { label: '即将恢复语音提醒', cls: 'bg-sky-100 text-sky-700' },
  'notify.on_unblock': { label: '恢复上网语音提醒', cls: 'bg-emerald-100 text-emerald-700' },
  'notify.manual_allow': { label: '手动允许语音提醒', cls: 'bg-emerald-100 text-emerald-700' },
  'notify.manual_block': { label: '手动禁止语音提醒', cls: 'bg-rose-100 text-rose-700' },
  'notify.manual_auto': { label: '恢复按规则语音提醒', cls: 'bg-sky-100 text-sky-700' },
  'notify.rule_reset': { label: '重置计时语音提醒', cls: 'bg-sky-100 text-sky-700' },
  'notify.rule_change': { label: '规则变更语音提醒', cls: 'bg-indigo-100 text-indigo-700' },
  'notify.test': { label: '语音试播测试', cls: 'bg-indigo-100 text-indigo-700' },
  'ha.config_update': { label: '更新 HA 配置', cls: 'bg-indigo-50 text-indigo-700' },
  'router.create': { label: '添加路由器', cls: 'bg-indigo-100 text-indigo-700' },
  'router.update': { label: '修改路由器', cls: 'bg-indigo-50 text-indigo-700' },
  'router.delete': { label: '删除路由器', cls: 'bg-rose-50 text-rose-700' },
  'device.create': { label: '添加设备', cls: 'bg-emerald-50 text-emerald-700' },
  'device.update': { label: '修改设备', cls: 'bg-slate-100 text-slate-700' },
  'device.enable': { label: '启用设备', cls: 'bg-emerald-100 text-emerald-700' },
  'device.disable': { label: '停用设备', cls: 'bg-amber-100 text-amber-800' },
  'device.manual_allow': { label: '手动允许上网', cls: 'bg-emerald-100 text-emerald-700' },
  'device.manual_block': { label: '手动禁止上网', cls: 'bg-rose-100 text-rose-700' },
  'device.manual_auto': { label: '恢复按规则执行', cls: 'bg-sky-100 text-sky-700' },
  'device.delete': { label: '移除设备', cls: 'bg-rose-50 text-rose-700' },
  'policy.create': { label: '新建规则', cls: 'bg-teal-100 text-teal-800' },
  'policy.update': { label: '修改规则', cls: 'bg-indigo-50 text-indigo-700' },
  'policy.enable': { label: '启用规则', cls: 'bg-emerald-50 text-emerald-700' },
  'policy.disable': { label: '暂停规则', cls: 'bg-amber-50 text-amber-800' },
  'policy.reset': { label: '重置计时', cls: 'bg-sky-100 text-sky-700' },
  'policy.delete': { label: '删除规则', cls: 'bg-rose-50 text-rose-700' },
  'holiday.sync': { label: '同步节假日', cls: 'bg-purple-100 text-purple-700' },
  'auth.login': { label: '后台登录', cls: 'bg-emerald-50 text-emerald-700' },
  'auth.logout': { label: '退出登录', cls: 'bg-slate-100 text-slate-700' },
  'auth.login_failed': { label: '登录失败', cls: 'bg-rose-100 text-rose-700' },
  'audit.prune': { label: '清理日志', cls: 'bg-slate-100 text-slate-700' },
  'system.init': { label: '系统初始化', cls: 'bg-slate-100 text-slate-700' },
}

export function ActivitiesPage({ user }: { user: UserInfo }) {
  const [searchParams, setSearchParams] = useSearchParams()
  const [category, setCategory] = useState<'all' | 'execution' | 'operation'>(
    (searchParams.get('category') as 'all' | 'execution' | 'operation') || 'all',
  )
  const [deviceFilter, setDeviceFilter] = useState<string>(searchParams.get('device_id') || '')
  const [targetType, setTargetType] = useState<string>('all')
  const [statusFilter, setStatusFilter] = useState<string>('all')
  const [keyword, setKeyword] = useState<string>('')
  const [devices, setDevices] = useState<ManagedDevice[]>([])
  const [logs, setLogs] = useState<ActivityLog[]>([])
  const [loading, setLoading] = useState(true)

  const loadData = async () => {
    setLoading(true)
    try {
      const params = new URLSearchParams()
      params.set('limit', '150')
      if (category !== 'all') params.set('category', category)
      if (deviceFilter) params.set('device_id', deviceFilter)
      if (targetType !== 'all') params.set('target_type', targetType)
      if (statusFilter !== 'all') params.set('status', statusFilter)
      if (keyword.trim()) params.set('q', keyword.trim())

      const [logList, devList] = await Promise.all([
        apiRequest<ActivityLog[]>(`/activities?${params.toString()}`),
        apiRequest<ManagedDevice[]>('/devices').catch(() => []),
      ])
      setLogs(logList)
      setDevices(devList)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadData()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [category, deviceFilter, targetType, statusFilter])

  const updateCategory = (next: 'all' | 'execution' | 'operation') => {
    setCategory(next)
    const nextParams = new URLSearchParams(searchParams)
    if (next === 'all') nextParams.delete('category')
    else nextParams.set('category', next)
    setSearchParams(nextParams, { replace: true })
  }

  const updateDeviceFilter = (did: string) => {
    setDeviceFilter(did)
    const nextParams = new URLSearchParams(searchParams)
    if (!did) nextParams.delete('device_id')
    else nextParams.set('device_id', did)
    setSearchParams(nextParams, { replace: true })
  }

  const handleExportCSV = () => {
    const header = ['时间', '分类', '动作', '操作者', '来源IP', '设备', '结果', '详情', '下次触发']
    const rows = logs.map((l) => [
      new Date(l.created_at).toLocaleString(),
      l.category === 'execution' ? '规则执行' : '配置审计',
      ACTION_LABELS[l.action]?.label || l.action,
      l.username || 'system',
      l.client_ip || '',
      l.device_name || '',
      l.status,
      l.detail,
      l.next_trigger_desc || '',
    ])
    const csv =
      '\uFEFF' +
      [header, ...rows]
        .map((r) => r.map((cell) => `"${String(cell).replace(/"/g, '""')}"`).join(','))
        .join('\r\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `ikuai-guardian-audit-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }

  const handlePrune = async () => {
    if (!window.confirm('确定要清理 30 天前的历史审计日志吗？')) return
    try {
      const res = await apiRequest<{ deleted_count: number }>('/activities?before_days=30', {
        method: 'DELETE',
      })
      window.alert(`清理完成，共清理 ${res.deleted_count} 条历史记录`)
      await loadData()
    } catch (err) {
      window.alert(err instanceof Error ? err.message : '清理失败')
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">审计与行为动态</h1>
          <p className="text-sm text-slate-500 mt-1">
            完整追踪规则执行动态（含下次触发时间）、登录安全事件，以及路由器/设备/规则的全部配置变更审计。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={handleExportCSV}
            disabled={logs.length === 0}
            className="inline-flex items-center gap-1.5 px-3 py-2 bg-white border border-slate-300 hover:bg-slate-50 disabled:opacity-50 text-slate-700 text-xs font-medium rounded-lg cursor-pointer"
          >
            <Download className="w-3.5 h-3.5" />
            导出 CSV
          </button>
          {user.role === 'super_admin' && (
            <button
              onClick={handlePrune}
              className="inline-flex items-center gap-1.5 px-3 py-2 bg-white border border-rose-200 hover:bg-rose-50 text-rose-700 text-xs font-medium rounded-lg cursor-pointer"
            >
              <Trash2 className="w-3.5 h-3.5" />
              清理 30 天前
            </button>
          )}
          <button
            onClick={loadData}
            disabled={loading}
            className="inline-flex items-center gap-1.5 px-3 py-2 bg-slate-900 hover:bg-slate-800 text-white text-xs font-medium rounded-lg cursor-pointer"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </button>
        </div>
      </div>

      {/* Category Tabs */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-xl bg-slate-200/70 p-1 text-sm">
          {[
            { id: 'all', label: '全部记录', icon: Activity },
            { id: 'execution', label: '规则执行动态', icon: Zap },
            { id: 'operation', label: '配置审计日志', icon: Wrench },
          ].map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              onClick={() => updateCategory(id as 'all' | 'execution' | 'operation')}
              className={`inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg font-medium transition-colors cursor-pointer ${
                category === id
                  ? 'bg-white text-slate-900 shadow-xs'
                  : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              <Icon className="w-3.5 h-3.5" />
              {label}
            </button>
          ))}
        </div>

        {/* Multi-dimensional Filters */}
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-2.5" />
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && loadData()}
              placeholder="搜索详情 / 用户 / 设备..."
              className="pl-8 pr-3 py-1.5 border border-slate-300 bg-white rounded-lg text-xs w-44"
            />
          </div>
          <select
            value={targetType}
            onChange={(e) => setTargetType(e.target.value)}
            className="px-2.5 py-1.5 border border-slate-300 bg-white rounded-lg text-xs"
          >
            <option value="all">全部对象</option>
            <option value="router">路由器</option>
            <option value="device">控制设备</option>
            <option value="policy">管控规则</option>
            <option value="holiday">节假日</option>
            <option value="system">登录/系统</option>
          </select>
          <select
            value={deviceFilter}
            onChange={(e) => updateDeviceFilter(e.target.value)}
            className="px-2.5 py-1.5 border border-slate-300 bg-white rounded-lg text-xs"
          >
            <option value="">全部设备</option>
            {devices.map((d) => (
              <option key={d.id} value={String(d.id)}>
                {d.alias}
              </option>
            ))}
          </select>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="px-2.5 py-1.5 border border-slate-300 bg-white rounded-lg text-xs"
          >
            <option value="all">全部状态</option>
            <option value="success">成功</option>
            <option value="failed">失败</option>
          </select>
        </div>
      </div>

      {/* Timeline List */}
      <div className="bg-white rounded-xl border border-slate-200 overflow-hidden">
        {loading ? (
          <div className="p-8 text-center text-sm text-slate-400">正在加载审计与行为动态...</div>
        ) : logs.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-400">暂无符合条件的记录。</div>
        ) : (
          <div className="divide-y divide-slate-100">
            {logs.map((item) => {
              const meta = ACTION_LABELS[item.action] || {
                label: item.action,
                cls: 'bg-slate-100 text-slate-700',
              }
              const isExec = item.category === 'execution'
              return (
                <div
                  key={item.id}
                  className="p-4 flex flex-col sm:flex-row sm:items-start justify-between gap-2.5"
                >
                  <div className="space-y-1.5 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span
                        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium ${
                          isExec ? 'bg-amber-100 text-amber-900' : 'bg-slate-100 text-slate-600'
                        }`}
                      >
                        {isExec ? '执行' : '审计'}
                      </span>
                      <span className={`px-2 py-0.5 rounded text-xs font-medium ${meta.cls}`}>
                        {meta.label}
                      </span>
                      {item.status === 'failed' && (
                        <span className="px-1.5 py-0.5 rounded text-[11px] font-medium bg-rose-100 text-rose-700">
                          失败
                        </span>
                      )}
                      {item.device_name && (
                        <span className="text-xs font-medium text-slate-700">
                          设备：{item.device_name}
                        </span>
                      )}
                      <span className="text-xs text-slate-400">
                        {item.username || 'system'}
                        {item.client_ip ? ` (${item.client_ip})` : ''}
                      </span>
                    </div>
                    <p className="text-sm text-slate-800">{item.detail}</p>
                    {item.next_trigger_desc && (
                      <p className="inline-flex items-center gap-1.5 text-xs text-teal-800 bg-teal-50 border border-teal-200 px-2.5 py-1 rounded-lg">
                        <Clock className="w-3.5 h-3.5 shrink-0" />
                        <span>下次触发：{item.next_trigger_desc}</span>
                      </p>
                    )}
                  </div>
                  <div className="text-xs text-slate-400 font-mono shrink-0">
                    {new Date(item.created_at).toLocaleString()}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>
    </div>
  )
}
