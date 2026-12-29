import { FormEvent, useState } from 'react'
import { ShieldCheck } from 'lucide-react'
import { apiRequest } from '../lib/api'

interface SetupPageProps {
  defaultUsername: string
  version: string
  onInitialized: () => void
}

export function SetupPage({ defaultUsername, version, onInitialized }: SetupPageProps) {
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    if (password !== confirmPassword) {
      setError('两次输入的密码不一致')
      return
    }
    setLoading(true)
    try {
      await apiRequest('/setup/init', {
        method: 'POST',
        body: JSON.stringify({ password }),
      })
      onInitialized()
    } catch (err) {
      setError(err instanceof Error ? err.message : '初始化失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen flex flex-col items-center justify-center bg-slate-100 p-4">
      <div className="w-full max-w-md bg-white rounded-2xl shadow-sm border border-slate-200 p-7">
        <div className="flex items-center gap-2.5 mb-2">
          <ShieldCheck className="w-7 h-7 text-emerald-600" />
          <h1 className="text-xl font-bold text-slate-900">首次部署初始化</h1>
        </div>
        <p className="text-sm text-slate-500 mb-6">
          系统默认管理员用户名为{' '}
          <span className="font-mono font-semibold text-slate-800">{defaultUsername}</span>
          ，请先设定管理员登录密码（数据将持久化保存）。登录后即可在“路由器管理”中添加一台或多台爱快 4.0 路由器。
        </p>

        {error && (
          <div className="mb-4 p-3 rounded-lg bg-rose-50 text-rose-700 text-sm border border-rose-200">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-slate-700 mb-1">默认管理员用户名</label>
            <input
              type="text"
              readOnly
              value={defaultUsername}
              className="w-full px-3 py-2 border border-slate-200 bg-slate-100 text-slate-600 rounded-lg text-sm font-mono cursor-not-allowed"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-slate-700 mb-1">
              设置登录密码（至少 6 位）
            </label>
            <input
              type="password"
              required
              minLength={6}
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="请输入管理员密码"
              className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-slate-700 mb-1">确认登录密码</label>
            <input
              type="password"
              required
              minLength={6}
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              placeholder="请再次输入密码"
              className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
            />
          </div>

          <button
            type="submit"
            disabled={loading}
            className="w-full py-2.5 px-4 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white font-medium rounded-lg text-sm transition-colors cursor-pointer"
          >
            {loading ? '正在初始化...' : '完成初始化并进入登录'}
          </button>
        </form>
      </div>
      <p className="mt-5 text-xs text-slate-400 font-mono">
        ikuai-guardian · {version}
      </p>
    </div>
  )
}
