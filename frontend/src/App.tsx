import { useEffect, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { apiRequest, getToken, UserInfo } from './lib/api'
import { Layout } from './components/Layout'
import { SetupPage } from './pages/SetupPage'
import { LoginPage } from './pages/LoginPage'
import { DashboardPage } from './pages/DashboardPage'
import { RoutersPage } from './pages/RoutersPage'
import { DevicesPage } from './pages/DevicesPage'
import { SchedulesPage } from './pages/SchedulesPage'
import { ActivitiesPage } from './pages/ActivitiesPage'
import { SettingsPage } from './pages/SettingsPage'

export function App() {
  const [loading, setLoading] = useState(true)
  const [backendDown, setBackendDown] = useState(false)
  const [initialized, setInitialized] = useState(true)
  const [defaultUsername, setDefaultUsername] = useState('admin')
  const [appVersion, setAppVersion] = useState('0.1.0')
  const [user, setUser] = useState<UserInfo | null>(null)

  const bootstrap = async () => {
    setLoading(true)
    setBackendDown(false)
    try {
      const status = await apiRequest<{
        initialized: boolean
        default_username?: string
        version?: string
      }>('/setup/status')
      setInitialized(status.initialized)
      if (status.default_username) {
        setDefaultUsername(status.default_username)
      }
      if (status.version) {
        setAppVersion(status.version)
      }
      if (status.initialized && getToken()) {
        const me = await apiRequest<UserInfo>('/auth/me').catch(() => null)
        setUser(me)
      } else {
        setUser(null)
      }
    } catch {
      // 后端重启/重新部署期间短暂不可达时不清空本地 Token，提示重试重连
      setBackendDown(true)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    bootstrap()
  }, [])

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center text-slate-500 text-sm">
        正在加载爱快守护...
      </div>
    )
  }

  if (backendDown) {
    return (
      <div className="min-h-screen flex flex-col items-center justify-center gap-3 text-slate-600 text-sm">
        <p>后端服务正在启动或重新部署中，登录状态已保留...</p>
        <button
          onClick={bootstrap}
          className="px-4 py-2 bg-emerald-600 hover:bg-emerald-700 text-white rounded-lg text-xs font-medium cursor-pointer"
        >
          立即重试连接
        </button>
      </div>
    )
  }

  if (!initialized) {
    return (
      <SetupPage
        defaultUsername={defaultUsername}
        version={appVersion}
        onInitialized={() => setInitialized(true)}
      />
    )
  }

  if (!user) {
    return (
      <BrowserRouter>
        <Routes>
          <Route
            path="/login"
            element={
              <LoginPage
                defaultUsername={defaultUsername}
                version={appVersion}
                onLoginSuccess={setUser}
              />
            }
          />
          <Route path="*" element={<Navigate to="/login" replace />} />
        </Routes>
      </BrowserRouter>
    )
  }

  return (
    <BrowserRouter>
      <Layout user={user} version={appVersion} onLogout={() => setUser(null)}>
        <Routes>
          <Route path="/" element={<DashboardPage user={user} />} />
          <Route path="/routers" element={<RoutersPage user={user} />} />
          <Route path="/devices" element={<DevicesPage user={user} />} />
          <Route path="/schedules" element={<SchedulesPage user={user} />} />
          <Route path="/audit-logs" element={<ActivitiesPage user={user} />} />
          <Route path="/settings" element={<SettingsPage user={user} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Layout>
    </BrowserRouter>
  )
}
