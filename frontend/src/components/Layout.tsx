import { ReactNode, useState } from 'react'
import { NavLink, useNavigate } from 'react-router-dom'
import {
  LayoutDashboard,
  Router,
  Laptop,
  Clock,
  FileText,
  Settings,
  ShieldCheck,
  LogOut,
  Menu,
  X,
  Sun,
  Moon,
  Monitor,
} from 'lucide-react'
import { clearToken, UserInfo } from '../lib/api'
import { applyTheme, getStoredTheme, ThemeMode } from '../lib/theme'

interface LayoutProps {
  user: UserInfo
  onLogout: () => void
  children: ReactNode
}

const primaryNavItems = [
  { to: '/', label: '概览仪表盘', icon: LayoutDashboard },
  { to: '/devices', label: '设备管理', icon: Laptop },
  { to: '/schedules', label: '节假日与周期', icon: Clock },
  { to: '/audit-logs', label: '审计与动态', icon: FileText },
]

const systemNavItems = [
  { to: '/routers', label: '路由器管理', icon: Router },
  { to: '/settings', label: '系统设置', icon: Settings },
]

export function Layout({ user, onLogout, children }: LayoutProps) {
  const [mobileOpen, setMobileOpen] = useState(false)
  const [theme, setTheme] = useState<ThemeMode>(getStoredTheme())
  const navigate = useNavigate()

  const handleThemeChange = (mode: ThemeMode) => {
    setTheme(mode)
    applyTheme(mode)
  }

  const handleLogout = () => {
    clearToken()
    onLogout()
    navigate('/login')
  }

  return (
    <div className="min-h-screen flex bg-slate-50">
      {/* Desktop Sidebar */}
      <aside className="hidden md:flex md:flex-col w-60 bg-slate-900 text-slate-100 shrink-0">
        <div className="h-16 flex items-center gap-2.5 px-5 border-b border-slate-800">
          <ShieldCheck className="w-6 h-6 text-emerald-400" />
          <span className="font-semibold text-base tracking-tight">爱快守护</span>
        </div>
        <nav className="flex-1 p-3 flex flex-col justify-between">
          <div className="space-y-1">
            {primaryNavItems.map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                end={to === '/'}
                className={({ isActive }) =>
                  `flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-colors ${
                    isActive
                      ? 'bg-emerald-600 text-white'
                      : 'text-slate-300 hover:bg-slate-800 hover:text-white'
                  }`
                }
              >
                <Icon className="w-4 h-4" />
                {label}
              </NavLink>
            ))}
          </div>

          <div className="pt-3 mt-3 border-t border-slate-800 space-y-1">
            <p className="px-3 pb-1 text-[11px] font-medium uppercase tracking-wider text-slate-500">
              基础设施与设置
            </p>
            {systemNavItems.map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                className={({ isActive }) =>
                  `flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-colors ${
                    isActive
                      ? 'bg-emerald-600 text-white'
                      : 'text-slate-300 hover:bg-slate-800 hover:text-white'
                  }`
                }
              >
                <Icon className="w-4 h-4" />
                {label}
              </NavLink>
            ))}
          </div>
        </nav>
        <div className="p-3 border-t border-slate-800 space-y-3">
          {/* Theme Switcher */}
          <div className="grid grid-cols-3 gap-1 p-1 rounded-lg bg-slate-800/90 text-[11px]">
            {[
              { mode: 'light' as ThemeMode, label: '浅色', icon: Sun },
              { mode: 'dark' as ThemeMode, label: '深色', icon: Moon },
              { mode: 'system' as ThemeMode, label: '系统', icon: Monitor },
            ].map(({ mode, label, icon: Icon }) => (
              <button
                key={mode}
                type="button"
                onClick={() => handleThemeChange(mode)}
                className={`flex items-center justify-center gap-1 py-1.5 rounded-md font-medium transition-colors cursor-pointer ${
                  theme === mode
                    ? 'bg-emerald-600 text-white'
                    : 'text-slate-400 hover:text-white'
                }`}
              >
                <Icon className="w-3.5 h-3.5" />
                {label}
              </button>
            ))}
          </div>

          <div className="px-1 flex items-center justify-between">
            <div className="min-w-0">
              <p className="text-sm font-medium truncate">{user.username}</p>
              <p className="text-xs text-slate-400">{user.role}</p>
            </div>
            <button
              onClick={handleLogout}
              title="退出登录"
              className="p-2 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800 transition-colors cursor-pointer"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        </div>
      </aside>

      {/* Main Container */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Mobile Header */}
        <header className="md:hidden h-14 bg-slate-900 text-white flex items-center justify-between px-4">
          <div className="flex items-center gap-2">
            <ShieldCheck className="w-5 h-5 text-emerald-400" />
            <span className="font-semibold">爱快守护</span>
          </div>
          <button
            onClick={() => setMobileOpen(!mobileOpen)}
            className="p-1.5 rounded-md hover:bg-slate-800"
          >
            {mobileOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
          </button>
        </header>

        {/* Mobile Drawer */}
        {mobileOpen && (
          <div className="md:hidden bg-slate-900 text-slate-100 px-3 pb-3 space-y-1">
            {[...primaryNavItems, ...systemNavItems].map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                end={to === '/'}
                onClick={() => setMobileOpen(false)}
                className={({ isActive }) =>
                  `flex items-center gap-3 px-3 py-2 rounded-lg text-sm ${
                    isActive ? 'bg-emerald-600 text-white' : 'text-slate-300'
                  }`
                }
              >
                <Icon className="w-4 h-4" />
                {label}
              </NavLink>
            ))}
            <div className="pt-2 flex items-center gap-1.5">
              {[
                { mode: 'light' as ThemeMode, label: '浅色', icon: Sun },
                { mode: 'dark' as ThemeMode, label: '深色', icon: Moon },
                { mode: 'system' as ThemeMode, label: '跟随系统', icon: Monitor },
              ].map(({ mode, label, icon: Icon }) => (
                <button
                  key={mode}
                  type="button"
                  onClick={() => handleThemeChange(mode)}
                  className={`flex-1 inline-flex items-center justify-center gap-1 py-1.5 rounded-lg text-xs font-medium ${
                    theme === mode ? 'bg-emerald-600 text-white' : 'bg-slate-800 text-slate-300'
                  }`}
                >
                  <Icon className="w-3.5 h-3.5" />
                  {label}
                </button>
              ))}
            </div>
            <button
              onClick={handleLogout}
              className="w-full flex items-center gap-3 px-3 py-2 rounded-lg text-sm text-rose-300 hover:bg-slate-800"
            >
              <LogOut className="w-4 h-4" />
              退出登录 ({user.username})
            </button>
          </div>
        )}

        <main className="flex-1 p-5 md:p-8 max-w-6xl w-full mx-auto">{children}</main>
      </div>
    </div>
  )
}
