import { Link } from 'react-router-dom'
import { Shield, Router, ArrowRight } from 'lucide-react'
import { UserInfo } from '../lib/api'

export function SettingsPage({ user }: { user: UserInfo }) {
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">系统设置</h1>
        <p className="text-sm text-slate-500 mt-1">管理当前账号信息、后台 RBAC 权限及全局系统参数。</p>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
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
          <p className="text-xs text-slate-400 pt-2">
            后续将在此支持修改个人密码、管理家长/只读子账号及设备授权范围。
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
