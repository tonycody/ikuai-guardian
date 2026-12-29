import { FormEvent, useEffect, useState } from 'react'
import { CalendarDays, Plus, Trash2, RefreshCw, CheckCircle2, AlertCircle } from 'lucide-react'
import { apiRequest, HolidayOverride, UserInfo } from '../lib/api'

interface SyncResultItem {
  year: number
  added: number
  updated: number
  skipped: number
  error?: string
}

export function SchedulesPage({ user }: { user: UserInfo }) {
  const [holidays, setHolidays] = useState<HolidayOverride[]>([])
  const [loading, setLoading] = useState(true)
  const [syncing, setSyncing] = useState(false)
  const [syncYear, setSyncYear] = useState(new Date().getFullYear())
  const [date, setDate] = useState('')
  const [dayType, setDayType] = useState<'holiday' | 'workday'>('holiday')
  const [note, setNote] = useState('')
  const [saving, setSaving] = useState(false)
  const [msg, setMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null)

  const canManage = user.role === 'super_admin' || user.role === 'parent'

  const loadHolidays = async () => {
    setLoading(true)
    try {
      const list = await apiRequest<HolidayOverride[]>('/holidays')
      setHolidays(list)
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '加载节假日配置失败' })
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadHolidays()
  }, [])

  const handleSync = async () => {
    setMsg(null)
    setSyncing(true)
    try {
      const data = await apiRequest<{ results: SyncResultItem[]; reevaluated: boolean }>(
        '/holidays/sync',
        {
          method: 'POST',
          body: JSON.stringify({ year: Number(syncYear) }),
        },
      )
      const r = data.results?.[0]
      if (r?.error) {
        setMsg({ type: 'err', text: `同步 ${r.year} 年节假日失败：${r.error}` })
      } else if (r) {
        setMsg({
          type: 'ok',
          text: `已同步 ${r.year} 年中国法定节假日（新增 ${r.added} 条、更新 ${r.updated} 条、保留手动覆盖 ${r.skipped} 条），并已立即重评估所有运行中的规则！`,
        })
      }
      await loadHolidays()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '同步失败' })
    } finally {
      setSyncing(false)
    }
  }

  const handleAdd = async (e: FormEvent) => {
    e.preventDefault()
    if (!date) return
    setMsg(null)
    setSaving(true)
    try {
      await apiRequest('/holidays', {
        method: 'POST',
        body: JSON.stringify({ date, day_type: dayType, note }),
      })
      setDate('')
      setNote('')
      setMsg({ type: 'ok', text: '手动覆盖日期已保存，并已立即重评估运行中的规则' })
      await loadHolidays()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '保存失败' })
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async (id: number) => {
    setMsg(null)
    try {
      await apiRequest(`/holidays/${id}`, { method: 'DELETE' })
      setMsg({ type: 'ok', text: '已删除日期规则，并已立即重评估运行中的规则' })
      await loadHolidays()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '删除失败' })
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">节假日与时间周期</h1>
          <p className="text-sm text-slate-500 mt-1">
            系统每日自动从中国法定节假日数据源（holiday-cn）同步国务院放假与调休安排，同步或修改后会<strong>立即重评估所有运行中的规则</strong>（手动配置优先级高于自动同步）。
          </p>
        </div>

        {canManage && (
          <div className="flex items-center gap-2">
            <input
              type="number"
              min={2020}
              max={2035}
              value={syncYear}
              onChange={(e) => setSyncYear(Number(e.target.value))}
              className="w-24 px-2.5 py-2 border border-slate-300 bg-white rounded-lg text-sm font-mono"
            />
            <button
              onClick={handleSync}
              disabled={syncing}
              className="inline-flex items-center gap-1.5 px-4 py-2 bg-slate-900 hover:bg-slate-800 disabled:opacity-50 text-white text-sm font-medium rounded-lg cursor-pointer"
            >
              <RefreshCw className={`w-4 h-4 ${syncing ? 'animate-spin' : ''}`} />
              {syncing ? '同步中...' : '立即同步法定节假日'}
            </button>
          </div>
        )}
      </div>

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

      {canManage && (
        <form
          onSubmit={handleAdd}
          className="bg-white rounded-xl border border-slate-200 p-5 flex flex-wrap items-end gap-3"
        >
          <div>
            <label className="block text-xs font-medium text-slate-700 mb-1">手动覆盖日期</label>
            <input
              type="date"
              required
              value={date}
              onChange={(e) => setDate(e.target.value)}
              className="px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-slate-700 mb-1">日期类型</label>
            <select
              value={dayType}
              onChange={(e) => setDayType(e.target.value as 'holiday' | 'workday')}
              className="px-3 py-2 border border-slate-300 rounded-lg text-sm bg-white"
            >
              <option value="holiday">节假日（允许观影）</option>
              <option value="workday">调休工作日（禁止观影）</option>
            </select>
          </div>
          <div className="flex-1 min-w-44">
            <label className="block text-xs font-medium text-slate-700 mb-1">备注（可选）</label>
            <input
              type="text"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="例如：孩子寒假 / 学校放假"
              className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm"
            />
          </div>
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-1.5 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg cursor-pointer"
          >
            <Plus className="w-4 h-4" />
            添加手动覆盖
          </button>
        </form>
      )}

      <div className="bg-white rounded-xl border border-slate-200 overflow-hidden">
        <div className="px-5 py-3.5 border-b border-slate-100 flex items-center gap-2 font-semibold text-sm text-slate-800">
          <CalendarDays className="w-4 h-4 text-emerald-600" />
          已维护的节假日与调休清单 ({holidays.length})
        </div>
        {loading ? (
          <div className="p-6 text-center text-sm text-slate-400">加载中...</div>
        ) : holidays.length === 0 ? (
          <div className="p-8 text-center text-sm text-slate-400">
            暂未同步数据，点击右上角「立即同步法定节假日」自动拉取。
          </div>
        ) : (
          <div className="divide-y divide-slate-100 max-h-[520px] overflow-y-auto">
            {holidays.map((h) => (
              <div key={h.id} className="px-5 py-3 flex items-center justify-between gap-3 text-sm">
                <div className="flex items-center gap-2.5 flex-wrap">
                  <span className="font-mono font-medium text-slate-900">{h.date}</span>
                  <span
                    className={`px-2 py-0.5 rounded-full text-xs font-medium ${
                      h.day_type === 'holiday'
                        ? 'bg-emerald-100 text-emerald-700'
                        : 'bg-amber-100 text-amber-800'
                    }`}
                  >
                    {h.day_type === 'holiday' ? '节假日' : '调休工作日'}
                  </span>
                  <span
                    className={`px-1.5 py-0.5 rounded text-[11px] font-medium ${
                      h.source === 'manual'
                        ? 'bg-indigo-50 text-indigo-700'
                        : 'bg-slate-100 text-slate-500'
                    }`}
                  >
                    {h.source === 'manual' ? '手动覆盖' : '自动同步'}
                  </span>
                  {h.note && <span className="text-slate-500 text-xs">{h.note}</span>}
                </div>
                {canManage && (
                  <button
                    onClick={() => handleDelete(h.id)}
                    className="p-1.5 text-rose-600 hover:bg-rose-50 rounded-lg cursor-pointer"
                    title="删除"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
