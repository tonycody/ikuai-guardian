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
          <Route path="/schedules" element={<SchedulesPage user={user} />} />
          <Route path="/audit-logs" element={<ActivitiesPage user={user} />} />
          <Route path="/settings" element={<SettingsPage user={user} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </Layout>
    </BrowserRouter>
  )
}
