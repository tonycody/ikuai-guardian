import { useEffect, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { apiRequest, getToken, UserInfo } from './lib/api'
import { Layout } from './components/Layout'
import { SetupPage } from './pages/SetupPage'
import { LoginPage } from './pages/LoginPage'
import { DashboardPage } from './pages/DashboardPage'
import { RoutersPage } from './pages/RoutersPage'
import { DevicesPage } from './pages/DevicesPage'
import { SettingsPage } from './pages/SettingsPage'
import { PlaceholderPage } from './pages/PlaceholderPage'

export function App() {
  const [loading, setLoading] = useState(true)
  const [initialized, setInitialized] = useState(true)
  const [defaultUsername, setDefaultUsername] = useState('admin')
  const [user, setUser] = useState<UserInfo | null>(null)

  const bootstrap = async () => {
    setLoading(true)
    try {
      const status = await apiRequest<{ initialized: boolean; default_username?: string }>(
        '/setup/status',
      )
      setInitialized(status.initialized)
      if (status.default_username) {
        setDefaultUsername(status.default_username)
      }
      if (status.initialized && getToken()) {
        const me = await apiRequest<UserInfo>('/auth/me').catch(() => null)
        setUser(me)
      } else {
        setUser(null)
      }
    } catch {
      setUser(null)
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

  if (!initialized) {
    return (
      <SetupPage
        defaultUsername={defaultUsername}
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
            element={<LoginPage defaultUsername={defaultUsername} onLoginSuccess={setUser} />}
          />
          <Route path="*" element={<Navigate to="/login" replace />} />
        </Routes>
      </BrowserRouter>
    )
  }

  return (
    <BrowserRouter>
      <Layout user={user} onLogout={() => setUser(null)}>
        <Routes>
          <Route path="/" element={<DashboardPage user={user} />} />
          <Route path="/routers" element={<RoutersPage user={user} />} />
          <Route path="/devices" element={<DevicesPage user={user} />} />
          <Route
            path="/profiles"
            element={
              <PlaceholderPage
                title="家庭成员管理"
                description="将多台设备归属到家庭成员，支持按成员批量断网、放行与套用时间策略。"
                endpoints={[
                  'CRUD /api/v4.0/mac-objects',
                  'CRUD /api/v4.0/security/terminals',
                ]}
              />
            }
          />
          <Route
            path="/schedules"
            element={
              <PlaceholderPage
                title="时间周期与策略"
                description="配置工作日/周末/寒暑假时间周期模板、分时段限速及临时奖励放行。"
                endpoints={[
                  'CRUD /api/v4.0/time-objects',
                  'GET /api/v4.0/time-objects/ref',
                  'CRUD + PATCH /api/v4.0/security/app-protocols/professional/rules',
                ]}
              />
            }
          />
          <Route
            path="/audit-logs"
            element={
              <PlaceholderPage
                title="审计日志"
                description="记录后台所有断网、限速、周期变更与爱快规则对账记录。"
                endpoints={['GET /api/v1/audit-logs (本地 SQLite/PG 持久化)']}
              />
            }
          />
          <Route path="/settings" element={<SettingsPage user={user} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Layout>
    </BrowserRouter>
  )
}
