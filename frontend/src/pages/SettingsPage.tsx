import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Shield, Router, ArrowRight, Sun, Moon, Monitor, Palette } from 'lucide-react'
import { UserInfo } from '../lib/api'
import { applyTheme, getStoredTheme, ThemeMode } from '../lib/theme'

export function SettingsPage({ user }: { user: UserInfo }) {
  const [theme, setTheme] = useState<ThemeMode>(getStoredTheme())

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
      </div>
    </div>
  )
}
