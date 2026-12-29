import { FormEvent, useEffect, useState } from 'react'
import { CalendarDays, Plus, Trash2, CheckCircle2, AlertCircle } from 'lucide-react'
import { apiRequest, HolidayOverride, UserInfo } from '../lib/api'

export function SchedulesPage({ user }: { user: UserInfo }) {
  const [holidays, setHolidays] = useState<HolidayOverride[]>([])
  const [loading, setLoading] = useState(true)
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
      setMsg({ type: 'ok', text: '特殊日期规则已保存' })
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
      await loadHolidays()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '删除失败' })
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">节假日与时间周期</h1>
        <p className="text-sm text-slate-500 mt-1">
          系统默认将<strong>周六、周日</strong>识别为节假日，<strong>周一至周五</strong>识别为工作日。可在此配置法定节假日或调休补班日，供“观影休息（电视模式）”等策略优先匹配。
        </p>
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
            <label className="block text-xs font-medium text-slate-700 mb-1">日期</label>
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
              placeholder="例如：元旦假期 / 国庆调休"
              className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm"
            />
          </div>
          <button
            type="submit"
            disabled={saving}
            className="inline-flex items-center gap-1.5 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white text-sm font-medium rounded-lg cursor-pointer"
          >
            <Plus className="w-4 h-4" />
            添加覆盖日期
          </button>
        </form>
      )}

      <div className="bg-white rounded-xl border border-slate-200 overflow-hidden">
        <div className="px-5 py-3.5 border-b border-slate-100 flex items-center gap-2 font-semibold text-sm text-slate-800">
          <CalendarDays className="w-4 h-4 text-emerald-600" />
          已配置的特殊节假日 / 调休日 ({holidays.length})
        </div>
        {loading ? (
          <div className="p-6 text-center text-sm text-slate-400">加载中...</div>
        ) : holidays.length === 0 ? (
          <div className="p-8 text-center text-sm text-slate-400">
            暂未配置特殊日期覆盖（当前按默认周六/周日为节假日生效）。
          </div>
        ) : (
          <div className="divide-y divide-slate-100">
            {holidays.map((h) => (
              <div key={h.id} className="px-5 py-3 flex items-center justify-between gap-3 text-sm">
                <div className="flex items-center gap-3">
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
