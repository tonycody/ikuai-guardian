import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Activity, Clock, RefreshCw, Wrench, Zap } from 'lucide-react'
import { ActivityLog, apiRequest, ManagedDevice } from '../lib/api'

const ACTION_LABELS: Record<string, { label: string; cls: string }> = {
  'rule.rest_start': { label: '触发强制休息', cls: 'bg-rose-100 text-rose-700' },
  'rule.rest_end': { label: '休息结束放行', cls: 'bg-emerald-100 text-emerald-700' },
  'rule.block_window': { label: '非允许时段断网', cls: 'bg-slate-200 text-slate-700' },
  'rule.allow_window': { label: '允许时段放行', cls: 'bg-emerald-100 text-emerald-700' },
  'rule.watch_reset': { label: '关机超时清零', cls: 'bg-sky-100 text-sky-700' },
  'router.create': { label: '添加路由器', cls: 'bg-indigo-100 text-indigo-700' },
  'router.update': { label: '修改路由器', cls: 'bg-indigo-50 text-indigo-700' },
  'router.delete': { label: '删除路由器', cls: 'bg-rose-50 text-rose-700' },
  'device.create': { label: '添加设备', cls: 'bg-emerald-50 text-emerald-700' },
  'device.update': { label: '修改设备', cls: 'bg-slate-100 text-slate-700' },
  'device.enable': { label: '启用设备', cls: 'bg-emerald-100 text-emerald-700' },
  'device.disable': { label: '停用设备', cls: 'bg-amber-100 text-amber-800' },
  'device.delete': { label: '移除设备', cls: 'bg-rose-50 text-rose-700' },
  'policy.create': { label: '新建规则', cls: 'bg-teal-100 text-teal-800' },
  'policy.enable': { label: '启用规则', cls: 'bg-emerald-50 text-emerald-700' },
  'policy.disable': { label: '暂停规则', cls: 'bg-amber-50 text-amber-800' },
  'policy.reset': { label: '重置计时', cls: 'bg-sky-100 text-sky-700' },
  'policy.delete': { label: '删除规则', cls: 'bg-rose-50 text-rose-700' },
  'holiday.sync': { label: '同步节假日', cls: 'bg-purple-100 text-purple-700' },
  'system.init': { label: '系统初始化', cls: 'bg-slate-100 text-slate-700' },
}

export function ActivitiesPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const [category, setCategory] = useState<'all' | 'execution' | 'operation'>(
    (searchParams.get('category') as 'all' | 'execution' | 'operation') || 'all',
  )
  const [deviceFilter, setDeviceFilter] = useState<string>(searchParams.get('device_id') || '')
  const [devices, setDevices] = useState<ManagedDevice[]>([])
  const [logs, setLogs] = useState<ActivityLog[]>([])
  const [loading, setLoading] = useState(true)

  const loadData = async () => {
    setLoading(true)
    try {
      const params = new URLSearchParams()
      params.set('limit', '100')
      if (category !== 'all') params.set('category', category)
      if (deviceFilter) params.set('device_id', deviceFilter)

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
  }, [category, deviceFilter])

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

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">行为动态</h1>
          <p className="text-sm text-slate-500 mt-1">
            实时追踪规则执行动态（含下次触发/恢复时间）及路由器、设备、规则的全部配置变更记录。
          </p>
        </div>
        <button
          onClick={loadData}
          disabled={loading}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 bg-white border border-slate-300 hover:bg-slate-50 text-slate-700 text-sm font-medium rounded-lg cursor-pointer"
        >
          <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
          刷新动态
        </button>
      </div>

      {/* Tabs + Device Filter */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-xl bg-slate-200/70 p-1 text-sm">
          {[
            { id: 'all', label: '全部动态', icon: Activity },
            { id: 'execution', label: '规则执行动态', icon: Zap },
            { id: 'operation', label: '配置变更动态', icon: Wrench },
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

        <select
          value={deviceFilter}
          onChange={(e) => updateDeviceFilter(e.target.value)}
          className="px-3 py-2 border border-slate-300 bg-white rounded-lg text-sm"
        >
          <option value="">全部设备</option>
          {devices.map((d) => (
            <option key={d.id} value={String(d.id)}>
              {d.alias} ({d.router_name || `路由 #${d.router_id}`})
            </option>
          ))}
        </select>
      </div>

      {/* Timeline List */}
      <div className="bg-white rounded-xl border border-slate-200 overflow-hidden">
        {loading ? (
          <div className="p-8 text-center text-sm text-slate-400">正在加载行为动态...</div>
        ) : logs.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-400">暂无符合条件的行为动态记录。</div>
        ) : (
          <div className="divide-y divide-slate-100">
            {logs.map((item) => {
              const meta = ACTION_LABELS[item.action] || {
                label: item.action,
                cls: 'bg-slate-100 text-slate-700',
              }
              const isExec = item.category === 'execution'
              return (
                <div key={item.id} className="p-4 flex flex-col sm:flex-row sm:items-start justify-between gap-2.5">
                  <div className="space-y-1.5 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span
                        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium ${
                          isExec ? 'bg-amber-100 text-amber-900' : 'bg-slate-100 text-slate-600'
                        }`}
                      >
                        {isExec ? '执行' : '变更'}
                      </span>
                      <span className={`px-2 py-0.5 rounded text-xs font-medium ${meta.cls}`}>
                        {meta.label}
                      </span>
                      {item.device_name && (
                        <span className="text-xs font-medium text-slate-700">
                          设备：{item.device_name}
                        </span>
                      )}
                      <span className="text-xs text-slate-400">
                        操作者：{item.username || 'system'}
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
