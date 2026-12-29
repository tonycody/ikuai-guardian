import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  Shield,
  Router,
  ArrowRight,
  Sun,
  Moon,
  Monitor,
  Palette,
  RefreshCw,
  ArrowUpCircle,
  CheckCircle2,
  ExternalLink,
} from 'lucide-react'
import { apiRequest, UserInfo } from '../lib/api'
import { applyTheme, getStoredTheme, ThemeMode } from '../lib/theme'

interface VersionCheckInfo {
  current_version: string
  latest_version: string
  has_update: boolean
  release_url: string
  checked_at?: string
  error?: string
}

export function SettingsPage({ user }: { user: UserInfo }) {
  const [theme, setTheme] = useState<ThemeMode>(getStoredTheme())
  const [verInfo, setVerInfo] = useState<VersionCheckInfo | null>(null)
  const [checkingVer, setCheckingVer] = useState(false)

  const checkVersion = async (refresh = false) => {
    setCheckingVer(true)
    try {
      const data = await apiRequest<VersionCheckInfo>(
        `/system/version-check${refresh ? '?refresh=true' : ''}`,
      )
      setVerInfo(data)
    } catch {
      // ignore
    } finally {
      setCheckingVer(false)
    }
  }

  useEffect(() => {
    checkVersion(false)
  }, [])

  const handleThemeChange = (mode: ThemeMode) => {
    setTheme(mode)
    applyTheme(mode)
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">系统设置</h1>
        <p className="text-sm text-slate-500 mt-1">管理外观主题、当前账号信息及基础设施入口。</p>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {/* Theme Card */}
        <div className="bg-white rounded-xl border border-slate-200 p-6 space-y-3 md:col-span-2">
          <div className="flex items-center gap-2 text-slate-900 font-semibold text-base">
            <Palette className="w-5 h-5 text-emerald-600" />
            外观主题
          </div>
          <p className="text-xs text-slate-500">
            选择界面显示风格，支持浅色、深色以及自动跟随操作系统深浅色模式。
          </p>
          <div className="grid grid-cols-3 gap-3 max-w-md pt-1">
            {[
              { mode: 'light' as ThemeMode, label: '浅色模式', icon: Sun },
              { mode: 'dark' as ThemeMode, label: '深色模式', icon: Moon },
              { mode: 'system' as ThemeMode, label: '跟随系统', icon: Monitor },
            ].map(({ mode, label, icon: Icon }) => (
              <button
                key={mode}
                type="button"
                onClick={() => handleThemeChange(mode)}
                className={`flex flex-col items-center justify-center gap-1.5 py-3 px-2 rounded-xl border text-xs font-medium transition-colors cursor-pointer ${
                  theme === mode
                    ? 'bg-emerald-600 text-white border-emerald-600'
                    : 'bg-slate-50 text-slate-700 border-slate-200 hover:bg-slate-100'
                }`}
              >
                <Icon className="w-4 h-4" />
                {label}
              </button>
            ))}
          </div>
        </div>

        <div className="bg-white rounded-xl border border-slate-200 p-6 space-y-2">
          <div className="flex items-center gap-2 text-slate-900 font-semibold text-base">
            <Shield className="w-5 h-5 text-emerald-600" />
            当前登录账号
          </div>
          <p className="text-sm text-slate-600">
            用户名：<span className="font-mono font-medium text-slate-900">{user.username}</span>
          </p>
          <p className="text-sm text-slate-600">
            角色：<span className="font-mono font-medium text-slate-900">{user.role}</span>
          </p>
        </div>

        <Link
          to="/routers"
          className="bg-white rounded-xl border border-slate-200 p-6 hover:border-emerald-500 transition-colors flex flex-col justify-between"
        >
          <div className="space-y-2">
            <div className="flex items-center gap-2 text-slate-900 font-semibold text-base">
              <Router className="w-5 h-5 text-sky-600" />
              多爱快路由器管理
            </div>
            <p className="text-sm text-slate-500">
              前往路由器管理页面添加、编辑、删除多台爱快 4.0 路由器并测试 API 连通性。
            </p>
          </div>
          <div className="flex items-center gap-1 text-sm font-medium text-emerald-600 pt-4">
            进入路由器管理 <ArrowRight className="w-4 h-4" />
          </div>
        </Link>

        {/* Version & Update Check Card */}
        <div className="bg-white rounded-xl border border-slate-200 p-6 space-y-3 md:col-span-2">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-slate-900 font-semibold text-base">
              <ArrowUpCircle className="w-5 h-5 text-emerald-600" />
              系统版本与更新检测
            </div>
            <button
              type="button"
              disabled={checkingVer}
              onClick={() => checkVersion(true)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium bg-slate-100 hover:bg-slate-200 disabled:opacity-50 text-slate-700 transition-colors cursor-pointer"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${checkingVer ? 'animate-spin' : ''}`} />
              {checkingVer ? '检测中...' : '立即检查更新'}
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-4 text-sm text-slate-600">
            <span>
              当前版本：
              <span className="font-mono font-semibold text-slate-900">
                {verInfo?.current_version || '0.1.0'}
              </span>
            </span>
            {verInfo?.has_update ? (
              <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium bg-amber-50 text-amber-800 border border-amber-200">
                <ArrowUpCircle className="w-3.5 h-3.5 text-amber-600" />
                发现新版本 {verInfo.latest_version}（请按需自行拉取最新镜像升级）
                {verInfo.release_url && (
                  <a
                    href={verInfo.release_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-0.5 underline font-semibold ml-1"
                  >
                    查看发布页
                    <ExternalLink className="w-3 h-3" />
                  </a>
                )}
              </span>
            ) : verInfo?.error ? (
              <span className="text-xs text-slate-400">暂无法连接 GitHub 检测新版本</span>
            ) : verInfo ? (
              <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-700">
                <CheckCircle2 className="w-3.5 h-3.5" />
                当前已是最新版本
              </span>
            ) : null}
          </div>
        </div>
      </div>
    </div>
  )
}
