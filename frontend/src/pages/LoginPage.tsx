import { FormEvent, useState } from 'react'
import { ShieldCheck } from 'lucide-react'
import {
  apiRequest,
  clearRememberedCreds,
  loadRememberedCreds,
  saveRememberedCreds,
  setToken,
  UserInfo,
} from '../lib/api'

interface LoginPageProps {
  defaultUsername: string
  version: string
  onLoginSuccess: (user: UserInfo) => void
}

export function LoginPage({ defaultUsername, version, onLoginSuccess }: LoginPageProps) {
  const saved = loadRememberedCreds()
  const [username, setUsername] = useState(saved?.username || defaultUsername)
  const [password, setPassword] = useState(saved?.password || '')
  const [rememberMe, setRememberMe] = useState(true)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const data = await apiRequest<{ token: string; user: UserInfo }>('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password, remember_me: rememberMe }),
      })
      setToken(data.token, rememberMe)
      if (rememberMe) {
        saveRememberedCreds(username, password)
      } else {
        clearRememberedCreds()
      }
      onLoginSuccess(data.user)
    } catch (err) {
      setError(err instanceof Error ? err.message : '登录失败')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen flex flex-col items-center justify-center bg-slate-100 p-4">
      <div className="w-full max-w-sm bg-white rounded-2xl shadow-sm border border-slate-200 p-7">
        <div className="flex items-center gap-2.5 mb-2">
          <ShieldCheck className="w-7 h-7 text-emerald-600" />
          <h1 className="text-xl font-bold text-slate-900">爱快守护</h1>
        </div>
        <p className="text-sm text-slate-500 mb-6">登录爱快 4.0 家长控制后台</p>

        {error && (
          <div className="mb-4 p-3 rounded-lg bg-rose-50 text-rose-700 text-sm border border-rose-200">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-slate-700 mb-1">用户名</label>
            <input
              type="text"
              name="username"
              autoComplete="username"
              required
              autoFocus
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-slate-700 mb-1">密码</label>
            <input
              type="password"
              name="password"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
            />
          </div>

          <label className="flex items-center gap-2 text-sm text-slate-600 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={rememberMe}
              onChange={(e) => setRememberMe(e.target.checked)}
              className="rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
            />
            记住密码（30 天内免重复登录）
          </label>

          <button
            type="submit"
            disabled={loading}
            className="w-full py-2.5 px-4 bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white font-medium rounded-lg text-sm transition-colors cursor-pointer"
          >
            {loading ? '登录中...' : '登录'}
          </button>
        </form>
      </div>
      <p className="mt-5 text-xs text-slate-400 font-mono">
        ikuai-guardian · {version}
      </p>
    </div>
  )
}
