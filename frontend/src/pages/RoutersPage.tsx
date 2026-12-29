import { FormEvent, useEffect, useState } from 'react'
import {
  Plus,
  PlugZap,
  Trash2,
  Pencil,
  Star,
  CheckCircle2,
  AlertCircle,
  Router as RouterIcon,
  X,
} from 'lucide-react'
import { apiRequest, RouterConfig, UserInfo } from '../lib/api'

export function RoutersPage({ user }: { user: UserInfo }) {
  const [routers, setRouters] = useState<RouterConfig[]>([])
  const [loading, setLoading] = useState(true)
  const [testingId, setTestingId] = useState<number | null>(null)
  const [msg, setMsg] = useState<{ type: 'ok' | 'warn' | 'err'; text: string } | null>(null)

  // Modal state for Add / Edit
  const [modalOpen, setModalOpen] = useState(false)
  const [editing, setEditing] = useState<RouterConfig | null>(null)
  const [name, setName] = useState('')
  const [baseURL, setBaseURL] = useState('')
  const [token, setToken] = useState('')
  const [isDefault, setIsDefault] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const isAdmin = user.role === 'super_admin'

  const loadRouters = async () => {
    setLoading(true)
    try {
      const list = await apiRequest<RouterConfig[]>('/routers')
      setRouters(list)
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '加载路由器列表失败' })
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    loadRouters()
  }, [])

  const openCreateModal = () => {
    setEditing(null)
    setName('')
    setBaseURL('https://192.168.1.1')
    setToken('')
    setIsDefault(routers.length === 0)
    setModalOpen(true)
  }

  const openEditModal = (r: RouterConfig) => {
    setEditing(r)
    setName(r.name)
    setBaseURL(r.base_url)
    setToken('')
    setIsDefault(r.is_default)
    setModalOpen(true)
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setMsg(null)
    setSubmitting(true)
    try {
      if (editing) {
        await apiRequest(`/routers/${editing.id}`, {
          method: 'PUT',
          body: JSON.stringify({ name, base_url: baseURL, token, is_default: isDefault }),
        })
        setMsg({ type: 'ok', text: `路由器「${name || baseURL}」已更新` })
      } else {
        await apiRequest('/routers', {
          method: 'POST',
          body: JSON.stringify({ name, base_url: baseURL, token, is_default: isDefault }),
        })
        setMsg({ type: 'ok', text: `路由器「${name || baseURL}」已添加` })
      }
      setModalOpen(false)
      await loadRouters()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '保存失败' })
    } finally {
      setSubmitting(false)
    }
  }

  const handleDelete = async (r: RouterConfig) => {
    if (
      !window.confirm(
        `确定要删除路由器「${r.name}」(${r.base_url}) 吗？\n系统将同步清理该路由器下所有受控设备及其在爱快上配置的全部托管规则。`,
      )
    ) {
      return
    }
    setMsg(null)
    try {
      await apiRequest(`/routers/${r.id}`, { method: 'DELETE' })
      setMsg({ type: 'ok', text: `已删除路由器「${r.name}」并逆向清理了爱快托管规则` })
      await loadRouters()
    } catch (err) {
      const errText = err instanceof Error ? err.message : '删除失败'
      if (
        window.confirm(
          `逆向清理爱快规则失败：\n${errText}\n\n是否强制仅删除本地记录？（注意：路由器若随后上线，需手动在爱快后台删除 ig_ 开头的残留规则）`,
        )
      ) {
        try {
          await apiRequest(`/routers/${r.id}?force=true`, { method: 'DELETE' })
          setMsg({ type: 'ok', text: `已强制删除本地路由器「${r.name}」记录` })
          await loadRouters()
        } catch (err2) {
          setMsg({ type: 'err', text: err2 instanceof Error ? err2.message : '强制删除失败' })
        }
      } else {
        setMsg({ type: 'err', text: errText })
      }
    }
  }

  const handleSetDefault = async (r: RouterConfig) => {
    setMsg(null)
    try {
      await apiRequest(`/routers/${r.id}/default`, { method: 'POST' })
      setMsg({ type: 'ok', text: `已将「${r.name}」设为默认路由` })
      await loadRouters()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '操作失败' })
    }
  }

  const handleTest = async (r: RouterConfig) => {
    setMsg(null)
    setTestingId(r.id)
    try {
      const res = await apiRequest<{ status: string; mac_mode?: unknown }>(`/routers/${r.id}/test`, {
        method: 'POST',
      })
      const isWhitelistMode = (raw: unknown): boolean => {
        if (!raw || typeof raw !== 'object') return false
        const obj = raw as Record<string, unknown>
        if (obj.acl_mac === 1 || obj.acl_mac === '1') return true
        if (obj.data && typeof obj.data === 'object') {
          if (Array.isArray(obj.data)) {
            return obj.data.some((item) => isWhitelistMode(item))
          }
          return isWhitelistMode(obj.data)
        }
        return false
      }
      if (isWhitelistMode(res?.mac_mode)) {
        setMsg({
          type: 'warn',
          text: `「${r.name}」连接成功，但检测到爱快 MAC 访问控制当前为「白名单模式 (acl_mac=1)」。本系统依赖黑名单模式实施断网控制，请在爱快后台「安全设置 → MAC 访问控制」中切换为黑名单模式，否则断网规则将反向生效！`,
        })
      } else {
        setMsg({ type: 'ok', text: `「${r.name}」连接成功！爱快 4.0 API 响应正常，MAC 黑名单模式校验通过。` })
      }
      await loadRouters()
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : '连接测试失败' })
      await loadRouters()
    } finally {
      setTestingId(null)
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">路由器管理</h1>
          <p className="text-sm text-slate-500 mt-1">
            支持统一纳管多台爱快 4.0 路由器，每台路由需配置主机地址与 API Bearer 令牌。
          </p>
        </div>
        {isAdmin && (
          <button
            onClick={openCreateModal}
            className="inline-flex items-center gap-2 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-medium rounded-lg transition-colors cursor-pointer"
          >
            <Plus className="w-4 h-4" />
            添加路由器
          </button>
        )}
      </div>

      {msg && (
        <div
          className={`flex items-center gap-2 p-3.5 rounded-xl text-sm border ${
            msg.type === 'ok'
              ? 'bg-emerald-50 text-emerald-800 border-emerald-200'
              : msg.type === 'warn'
                ? 'bg-amber-50 text-amber-800 border-amber-200'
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

      {loading ? (
        <div className="bg-white rounded-xl border border-slate-200 p-8 text-center text-sm text-slate-500">
          正在加载路由器列表...
        </div>
      ) : routers.length === 0 ? (
        <div className="bg-white rounded-xl border border-dashed border-slate-300 p-10 text-center">
          <RouterIcon className="w-10 h-10 text-slate-300 mx-auto mb-3" />
          <p className="text-sm font-medium text-slate-700">尚未添加任何爱快 4.0 路由器</p>
          <p className="text-xs text-slate-500 mt-1 mb-4">
            请先添加至少一台爱快路由器（填写主机地址与 API 令牌）以开始设备同步与家长控制。
          </p>
          {isAdmin && (
            <button
              onClick={openCreateModal}
              className="inline-flex items-center gap-2 px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white text-sm font-medium rounded-lg cursor-pointer"
            >
              <Plus className="w-4 h-4" />
              立即添加第一台路由器
            </button>
          )}
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {routers.map((r) => (
            <div
              key={r.id}
              className="bg-white rounded-xl border border-slate-200 p-5 flex flex-col justify-between gap-4"
            >
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-2 min-w-0">
                    <RouterIcon className="w-5 h-5 text-slate-600 shrink-0" />
                    <h3 className="font-semibold text-slate-900 truncate">{r.name}</h3>
                    {r.is_default && (
                      <span className="px-2 py-0.5 rounded-full text-xs font-medium bg-amber-100 text-amber-800 shrink-0">
                        默认
                      </span>
                    )}
                  </div>
                  <span
                    className={`px-2.5 py-0.5 rounded-full text-xs font-medium shrink-0 ${
                      r.status === 'online'
                        ? 'bg-emerald-100 text-emerald-700'
                        : r.status === 'offline'
                          ? 'bg-rose-100 text-rose-700'
                          : 'bg-slate-100 text-slate-600'
                    }`}
                  >
                    {r.status === 'online' ? '在线' : r.status === 'offline' ? '离线' : '未检测'}
                  </span>
                </div>
                <div className="text-xs text-slate-500 space-y-1 font-mono">
                  <p className="truncate">主机地址：{r.base_url}</p>
                  <p>API 令牌：{r.has_token ? '已配置 (Bearer Token)' : '未配置'}</p>
                </div>
              </div>

              {isAdmin && (
                <div className="flex flex-wrap items-center gap-2 pt-3 border-t border-slate-100">
                  <button
                    onClick={() => handleTest(r)}
                    disabled={testingId === r.id}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium bg-slate-900 hover:bg-slate-800 disabled:opacity-50 text-white rounded-lg cursor-pointer"
                  >
                    <PlugZap className="w-3.5 h-3.5" />
                    {testingId === r.id ? '测试中...' : '测试连通'}
                  </button>
                  <button
                    onClick={() => openEditModal(r)}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-lg cursor-pointer"
                  >
                    <Pencil className="w-3.5 h-3.5" />
                    编辑
                  </button>
                  {!r.is_default && (
                    <button
                      onClick={() => handleSetDefault(r)}
                      className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium bg-amber-50 hover:bg-amber-100 text-amber-800 rounded-lg cursor-pointer"
                    >
                      <Star className="w-3.5 h-3.5" />
                      设为默认
                    </button>
                  )}
                  <button
                    onClick={() => handleDelete(r)}
                    className="ml-auto inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50 rounded-lg cursor-pointer"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    删除
                  </button>
                </div>
              )}
            </div>
          ))}
        </div>
      )}

      {/* Add / Edit Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4">
          <div className="w-full max-w-md bg-white rounded-2xl shadow-lg border border-slate-200 p-6">
            <div className="flex items-center justify-between mb-4">
              <h2 className="text-lg font-semibold text-slate-900">
                {editing ? '编辑爱快路由器' : '添加爱快 4.0 路由器'}
              </h2>
              <button
                onClick={() => setModalOpen(false)}
                className="p-1 rounded-lg text-slate-400 hover:text-slate-600 hover:bg-slate-100 cursor-pointer"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <form onSubmit={handleSubmit} className="space-y-4">
              <div>
                <label className="block text-sm font-medium text-slate-700 mb-1">
                  路由器名称（备注）
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="例如：主路由 / 客厅路由"
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
                />
              </div>
              <div>
                <label className="block text-sm font-medium text-slate-700 mb-1">
                  主机地址 <span className="text-rose-500">*</span>
                </label>
                <input
                  type="text"
                  required
                  value={baseURL}
                  onChange={(e) => setBaseURL(e.target.value)}
                  placeholder="https://192.168.1.1"
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500"
                />
              </div>
              <div>
                <label className="block text-sm font-medium text-slate-700 mb-1">
                  API 令牌（Bearer Token）{' '}
                  {editing ? (
                    <span className="text-xs text-slate-400 font-normal">（留空则保持原令牌不变）</span>
                  ) : (
                    <span className="text-rose-500">*</span>
                  )}
                </label>
                <input
                  type="password"
                  required={!editing}
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  placeholder={editing ? '••••••••••••' : '请输入爱快 4.0 API Bearer Token'}
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500"
                />
              </div>
              <label className="flex items-center gap-2 text-sm text-slate-700 cursor-pointer">
                <input
                  type="checkbox"
                  checked={isDefault}
                  onChange={(e) => setIsDefault(e.target.checked)}
                  className="rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
                />
                设为默认路由器
              </label>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-100 rounded-lg cursor-pointer"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="px-4 py-2 text-sm font-medium bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white rounded-lg cursor-pointer"
                >
                  {submitting ? '保存中...' : editing ? '保存修改' : '确认添加'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  )
}
