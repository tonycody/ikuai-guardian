import { ReactNode, useEffect, useRef, useState } from 'react'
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
  Check,
  ChevronDown,
  UserCircle2,
  ArrowUpCircle,
  ExternalLink,
} from 'lucide-react'
import { apiRequest, clearToken, UserInfo } from '../lib/api'
import { applyTheme, getStoredTheme, ThemeMode } from '../lib/theme'

interface VersionCheckInfo {
  current_version: string
  latest_version: string
  has_update: boolean
  release_url: string
}

interface LayoutProps {
  user: UserInfo
  version: string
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

const THEME_OPTIONS: { mode: ThemeMode; label: string; icon: typeof Sun }[] = [
  { mode: 'light', label: '浅色模式', icon: Sun },
  { mode: 'dark', label: '深色模式', icon: Moon },
  { mode: 'system', label: '跟随系统', icon: Monitor },
]

export function Layout({ user, version, onLogout, children }: LayoutProps) {
  const [mobileOpen, setMobileOpen] = useState(false)
  const [theme, setTheme] = useState<ThemeMode>(getStoredTheme())
  const [themeMenuOpen, setThemeMenuOpen] = useState(false)
  const [updateInfo, setUpdateInfo] = useState<VersionCheckInfo | null>(null)
  const [updateBannerDismissed, setUpdateBannerDismissed] = useState(false)
  const themeMenuRef = useRef<HTMLDivElement>(null)
  const navigate = useNavigate()

  useEffect(() => {
    let active = true
    apiRequest<VersionCheckInfo>('/system/version-check')
      .then((info) => {
        if (active && info?.has_update) {
          setUpdateInfo(info)
        }
      })
      .catch(() => {
        // 静默忽略网络不可达时的版本检测失败
      })
    return () => {
      active = false
    }
  }, [])

  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (themeMenuRef.current && !themeMenuRef.current.contains(e.target as Node)) {
        setThemeMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    return () => document.removeEventListener('mousedown', handleClickOutside)
  }, [])

  const handleThemeChange = (mode: ThemeMode) => {
    setTheme(mode)
    applyTheme(mode)
    setThemeMenuOpen(false)
  }

  const handleLogout = () => {
    clearToken()
    onLogout()
    navigate('/login')
  }

  const currentThemeOption = THEME_OPTIONS.find((t) => t.mode === theme) ?? THEME_OPTIONS[2]
  const CurrentThemeIcon = currentThemeOption.icon

  const navLinkClass = ({ isActive }: { isActive: boolean }) =>
    `flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-colors ${
      isActive
        ? 'bg-emerald-50 text-emerald-700 font-semibold'
        : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900'
    }`

  return (
    <div className="min-h-screen flex bg-slate-50">
      {/* Desktop Sidebar (自适应浅色/深色主题，固定视口高度，长页面滚动时底部菜单不消失) */}
      <aside className="hidden md:flex md:flex-col w-60 h-screen sticky top-0 overflow-y-auto bg-white border-r border-slate-200 shrink-0">
        <div className="h-14 flex items-center gap-2.5 px-5 border-b border-slate-200">
          <ShieldCheck className="w-6 h-6 text-emerald-600" />
          <span className="font-semibold text-base tracking-tight text-slate-900">爱快守护</span>
        </div>
        <nav className="flex-1 p-3 flex flex-col justify-between">
          <div className="space-y-1">
            {primaryNavItems.map(({ to, label, icon: Icon }) => (
              <NavLink key={to} to={to} end={to === '/'} className={navLinkClass}>
                <Icon className="w-4 h-4" />
                {label}
              </NavLink>
            ))}
          </div>

          <div className="pt-3 mt-3 border-t border-slate-200 space-y-1">
            <p className="px-3 pb-1 text-[11px] font-medium uppercase tracking-wider text-slate-400">
              基础设施与设置
            </p>
            {systemNavItems.map(({ to, label, icon: Icon }) => (
              <NavLink key={to} to={to} className={navLinkClass}>
                <Icon className="w-4 h-4" />
                {label}
              </NavLink>
            ))}
          </div>
        </nav>

        {/* Sidebar Footer Version */}
        <div className="px-4 py-3 border-t border-slate-200 flex items-center justify-between gap-2 text-xs text-slate-400">
          <span className="font-mono">版本 {version}</span>
          {updateInfo?.has_update ? (
            <a
              href={updateInfo.release_url}
              target="_blank"
              rel="noopener noreferrer"
              title={`发现新版本 ${updateInfo.latest_version}，点击前往 GitHub 查看更新`}
              className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium bg-amber-50 text-amber-700 border border-amber-200 hover:bg-amber-100 transition-colors"
            >
              <ArrowUpCircle className="w-3 h-3" />
              新版本 {updateInfo.latest_version}
            </a>
          ) : (
            <span>爱快守护</span>
          )}
        </div>
      </aside>

      {/* Main Container */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Unified Top Header Bar (Desktop & Mobile) */}
        <header className="h-14 bg-white border-b border-slate-200 px-4 md:px-6 flex items-center justify-between gap-3 sticky top-0 z-30">
          <div className="flex items-center gap-2.5">
            <button
              onClick={() => setMobileOpen(!mobileOpen)}
              className="md:hidden p-1.5 rounded-lg text-slate-600 hover:bg-slate-100 cursor-pointer"
              aria-label="切换菜单"
            >
              {mobileOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
            </button>
            <div className="flex md:hidden items-center gap-2">
              <ShieldCheck className="w-5 h-5 text-emerald-600" />
              <span className="font-semibold text-sm text-slate-900">爱快守护</span>
            </div>
            <span className="hidden md:inline text-xs text-slate-400">
              爱快 4.0 家庭网络与设备管控中心
            </span>
          </div>

          {/* Right Controls: Update Notice + Theme Dropdown + User Info + Logout */}
          <div className="flex items-center gap-2.5 sm:gap-3">
            {updateInfo?.has_update && !updateBannerDismissed && (
              <div className="hidden sm:inline-flex items-center gap-1.5 pl-2.5 pr-1.5 py-1 rounded-full text-xs font-medium bg-amber-50 text-amber-800 border border-amber-200">
                <a
                  href={updateInfo.release_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  title="点击前往 GitHub 查看新版本并自行升级"
                  className="inline-flex items-center gap-1 hover:underline"
                >
                  <ArrowUpCircle className="w-3.5 h-3.5 text-amber-600" />
                  <span>发现新版本 {updateInfo.latest_version}</span>
                  <ExternalLink className="w-3 h-3 opacity-75" />
                </a>
                <button
                  type="button"
                  onClick={() => setUpdateBannerDismissed(true)}
                  title="本次会话暂不提醒"
                  className="p-0.5 rounded-full hover:bg-amber-200/60 cursor-pointer"
                >
                  <X className="w-3 h-3" />
                </button>
              </div>
            )}

            {/* Theme Dropdown */}
            <div className="relative" ref={themeMenuRef}>
              <button
                type="button"
                onClick={() => setThemeMenuOpen((prev) => !prev)}
                title={`主题：${currentThemeOption.label}`}
                aria-expanded={themeMenuOpen}
                aria-haspopup="menu"
                className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium text-slate-600 hover:text-slate-900 hover:bg-slate-100 border border-slate-200 transition-colors cursor-pointer"
              >
                <CurrentThemeIcon className="w-4 h-4" />
                <span className="hidden sm:inline">{currentThemeOption.label}</span>
                <ChevronDown className="w-3.5 h-3.5 text-slate-400" />
              </button>

              {themeMenuOpen && (
                <div
                  role="menu"
                  className="absolute right-0 mt-1.5 w-36 rounded-xl bg-white border border-slate-200 shadow-lg py-1 z-50"
                >
                  {THEME_OPTIONS.map(({ mode, label, icon: Icon }) => {
                    const selected = theme === mode
                    return (
                      <button
                        key={mode}
                        type="button"
                        role="menuitem"
                        onClick={() => handleThemeChange(mode)}
                        className={`w-full flex items-center justify-between px-3 py-2 text-xs transition-colors cursor-pointer ${
                          selected
                            ? 'text-emerald-700 bg-emerald-50 font-medium'
                            : 'text-slate-700 hover:bg-slate-100'
                        }`}
                      >
                        <span className="inline-flex items-center gap-2">
                          <Icon className="w-3.5 h-3.5" />
                          {label}
                        </span>
                        {selected && <Check className="w-3.5 h-3.5" />}
                      </button>
                    )
                  })}
                </div>
              )}
            </div>

            <div className="h-5 w-px bg-slate-200 hidden sm:block" />

            <div className="flex items-center gap-2 text-sm">
              <UserCircle2 className="w-5 h-5 text-emerald-600 shrink-0" />
              <div className="hidden sm:flex items-center gap-1.5">
                <span className="font-medium text-slate-800">{user.username}</span>
                <span className="px-1.5 py-0.5 rounded text-[11px] font-medium bg-slate-100 text-slate-500">
                  {user.role}
                </span>
              </div>
              <button
                onClick={handleLogout}
                title="退出登录"
                className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-xs font-medium text-slate-600 hover:text-rose-600 hover:bg-rose-50 transition-colors cursor-pointer"
              >
                <LogOut className="w-3.5 h-3.5" />
                <span className="hidden sm:inline">退出</span>
              </button>
            </div>
          </div>
        </header>

        {/* Mobile Drawer */}
        {mobileOpen && (
          <div className="md:hidden bg-white border-b border-slate-200 px-3 py-3 space-y-1">
            {[...primaryNavItems, ...systemNavItems].map(({ to, label, icon: Icon }) => (
              <NavLink
                key={to}
                to={to}
                end={to === '/'}
                onClick={() => setMobileOpen(false)}
                className={navLinkClass}
              >
                <Icon className="w-4 h-4" />
                {label}
              </NavLink>
            ))}
            <div className="pt-2 mt-2 border-t border-slate-200 px-3 flex items-center justify-between text-xs text-slate-400 font-mono">
              <span>ikuai-guardian · {version}</span>
              {updateInfo?.has_update && (
                <a
                  href={updateInfo.release_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex items-center gap-1 text-amber-700 font-sans font-medium"
                >
                  <ArrowUpCircle className="w-3.5 h-3.5" />
                  新版本 {updateInfo.latest_version}
                </a>
              )}
            </div>
          </div>
        )}

        <main className="flex-1 p-5 md:p-8 max-w-6xl w-full mx-auto">{children}</main>
      </div>
    </div>
  )
}
