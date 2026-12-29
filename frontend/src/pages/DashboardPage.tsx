import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { Activity, Laptop, Clock, Router, ArrowRight } from 'lucide-react'
import { apiRequest, HealthInfo, ManagedDevice, RouterConfig, UserInfo } from '../lib/api'

export function DashboardPage({ user }: { user: UserInfo }) {
  const [health, setHealth] = useState<HealthInfo | null>(null)
  const [routers, setRouters] = useState<RouterConfig[]>([])
  const [devices, setDevices] = useState<ManagedDevice[]>([])

  useEffect(() => {
    apiRequest<HealthInfo>('/health').then(setHealth).catch(() => null)
    apiRequest<RouterConfig[]>('/routers').then(setRouters).catch(() => [])
    apiRequest<ManagedDevice[]>('/devices').then(setDevices).catch(() => [])
  }, [])

  const onlineRouters = routers.filter((r) => r.status === 'online').length
  const activePoliciesCount = devices.reduce(
    (acc, d) => acc + (d.policies?.filter((p) => p.enabled).length ?? 0),
    0,
  )

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">概览仪表盘</h1>
        <p className="text-sm text-slate-500 mt-1">
          欢迎回来，{user.username}（角色：{user.role}）。基础框架已运行就绪，可逐步接入设备管控与周期策略。
        </p>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <div className="bg-white rounded-xl border border-slate-200 p-5">
          <div className="flex items-center justify-between text-slate-500 text-sm">
            <span>服务状态</span>
            <Activity className="w-4 h-4 text-emerald-500" />
          </div>
          <p className="mt-2 text-2xl font-semibold text-slate-900">
            {health ? '运行中' : '检测中'}
          </p>
          <p className="mt-1 text-xs text-slate-400">版本：{health?.version ?? '-'}</p>
        </div>

        <div className="bg-white rounded-xl border border-slate-200 p-5">
          <div className="flex items-center justify-between text-slate-500 text-sm">
            <span>爱快路由器</span>
            <Router className="w-4 h-4 text-sky-500" />
          </div>
          <p className="mt-2 text-2xl font-semibold text-slate-900">
            {onlineRouters} / {routers.length}
          </p>
          <p className="mt-1 text-xs text-slate-400 truncate">
            {routers.length > 0 ? '在线 / 总配置数' : '请前往路由器管理添加'}
          </p>
        </div>

        <div className="bg-white rounded-xl border border-slate-200 p-5">
          <div className="flex items-center justify-between text-slate-500 text-sm">
            <span>受控设备数</span>
            <Laptop className="w-4 h-4 text-indigo-500" />
          </div>
          <p className="mt-2 text-2xl font-semibold text-slate-900">{devices.length}</p>
          <p className="mt-1 text-xs text-slate-400">已纳管控制设备总数</p>
        </div>

        <div className="bg-white rounded-xl border border-slate-200 p-5">
          <div className="flex items-center justify-between text-slate-500 text-sm">
            <span>生效规则数</span>
            <Clock className="w-4 h-4 text-amber-500" />
          </div>
          <p className="mt-2 text-2xl font-semibold text-slate-900">{activePoliciesCount}</p>
          <p className="mt-1 text-xs text-slate-400">断网 / 限速周期规则</p>
        </div>
      </div>

      <div className="bg-white rounded-xl border border-slate-200 p-6">
        <h2 className="text-base font-semibold text-slate-900 mb-3">快速开始</h2>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <Link
            to="/routers"
            className="flex items-center justify-between p-4 rounded-xl border border-slate-200 hover:border-emerald-500 hover:bg-emerald-50/30 transition-colors"
          >
            <div>
              <p className="font-medium text-slate-900 text-sm">1. 添加爱快 4.0 路由器</p>
              <p className="text-xs text-slate-500 mt-1">
                支持纳管多台爱快路由，填写主机地址与 API Bearer 令牌并测试连通性
              </p>
            </div>
            <ArrowRight className="w-4 h-4 text-slate-400 shrink-0" />
          </Link>

          <Link
            to="/devices"
            className="flex items-center justify-between p-4 rounded-xl border border-slate-200 hover:border-emerald-500 hover:bg-emerald-50/30 transition-colors"
          >
            <div>
              <p className="font-medium text-slate-900 text-sm">2. 同步设备并开启家长控制</p>
              <p className="text-xs text-slate-500 mt-1">
                后续将在此实现设备选择、一键断网、QoS 限速与多周期策略
              </p>
            </div>
            <ArrowRight className="w-4 h-4 text-slate-400 shrink-0" />
          </Link>
        </div>
      </div>
    </div>
  )
}
