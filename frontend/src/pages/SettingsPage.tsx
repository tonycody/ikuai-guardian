import { FormEvent, useEffect, useState } from 'react'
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
  AlertCircle,
  ExternalLink,
  Volume2,
  PlugZap,
  Save,
} from 'lucide-react'
import {
  apiRequest,
  HATTSEngine,
  HomeAssistantConfig,
  UserInfo,
} from '../lib/api'
import { applyTheme, getStoredTheme, ThemeMode } from '../lib/theme'

interface VersionCheckInfo {
  current_version: string
  latest_version: string
  has_update: boolean
  release_url: string
  checked_at?: string
  error?: string
}

interface HATestResult {
  status: string
  version: string
  location_name: string
  latency_ms: number
  speaker_count: number
  tts_engines?: HATTSEngine[]
}

export function SettingsPage({ user }: { user: UserInfo }) {
  const [theme, setTheme] = useState<ThemeMode>(getStoredTheme())
  const [verInfo, setVerInfo] = useState<VersionCheckInfo | null>(null)
  const [checkingVer, setCheckingVer] = useState(false)

  // Home Assistant 平台级集成配置
  const [haConfig, setHaConfig] = useState<HomeAssistantConfig | null>(null)
  const [haEnabled, setHaEnabled] = useState(false)
  const [haBaseUrl, setHaBaseUrl] = useState('')
  const [haToken, setHaToken] = useState('')
  const [haDefaultTTS, setHaDefaultTTS] = useState('')
  const [haTTSEngines, setHaTTSEngines] = useState<HATTSEngine[]>([])
  const [haSaving, setHaSaving] = useState(false)
  const [haTesting, setHaTesting] = useState(false)
  const [haMsg, setHaMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null)

  const isAdmin = user.role === 'super_admin'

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

  const loadHAConfig = async () => {
    try {
      const data = await apiRequest<HomeAssistantConfig>('/integrations/homeassistant')
      setHaConfig(data)
      setHaEnabled(!!data.enabled)
      setHaBaseUrl(data.base_url || '')
      setHaDefaultTTS(data.default_tts_entity || '')
    } catch {
      // ignore
    }
  }

  useEffect(() => {
    checkVersion(false)
    loadHAConfig()
  }, [])

  const handleThemeChange = (mode: ThemeMode) => {
    setTheme(mode)
    applyTheme(mode)
  }

  const handleSaveHA = async (e: FormEvent) => {
    e.preventDefault()
    setHaMsg(null)
    setHaSaving(true)
    try {
      const saved = await apiRequest<HomeAssistantConfig>('/integrations/homeassistant', {
        method: 'PUT',
        body: JSON.stringify({
          enabled: haEnabled,
          base_url: haBaseUrl.trim(),
          token: haToken.trim(),
          default_tts_entity: haDefaultTTS.trim(),
        }),
      })
      setHaConfig(saved)
      setHaToken('')
      setHaMsg({ type: 'ok', text: 'Home Assistant 接入配置已保存' })
    } catch (err) {
      setHaMsg({ type: 'err', text: err instanceof Error ? err.message : '保存失败' })
    } finally {
      setHaSaving(false)
    }
  }

  const handleTestHA = async () => {
    setHaMsg(null)
    setHaTesting(true)
    try {
      const res = await apiRequest<HATestResult>('/integrations/homeassistant/test', {
        method: 'POST',
        body: JSON.stringify({
          base_url: haBaseUrl.trim(),
          token: haToken.trim(),
        }),
      })
      if (res.tts_engines && res.tts_engines.length > 0) {
        setHaTTSEngines(res.tts_engines)
        if (!haDefaultTTS) {
          setHaDefaultTTS(res.tts_engines[0].id)
        }
      }
      setHaMsg({
        type: 'ok',
        text: `连接成功！Home Assistant ${res.version || ''}${res.location_name ? ` (${res.location_name})` : ''} · 延迟 ${res.latency_ms}ms · 发现 ${res.speaker_count} 个音箱实体`,
      })
      setHaConfig((prev) => (prev ? { ...prev, status: 'online', last_error: '' } : prev))
    } catch (err) {
      const errText = err instanceof Error ? err.message : '连接测试失败'
      setHaMsg({ type: 'err', text: errText })
      setHaConfig((prev) => (prev ? { ...prev, status: 'offline', last_error: errText } : prev))
    } finally {
      setHaTesting(false)
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">系统设置</h1>
        <p className="text-sm text-slate-500 mt-1">管理外观主题、Home Assistant 语音通知集成、当前账号及基础设施入口。</p>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {/* Home Assistant Integration Card */}
        <div className="bg-white rounded-xl border border-slate-200 p-6 space-y-4 md:col-span-2">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2 text-slate-900 font-semibold text-base">
              <Volume2 className="w-5 h-5 text-sky-600" />
              Home Assistant 语音通知接入
              {haConfig?.status === 'online' && (
                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-medium bg-emerald-100 text-emerald-700">
                  <span className="w-1.5 h-1.5 rounded-full bg-emerald-500" />
                  已连通
                </span>
              )}
              {haConfig?.status === 'offline' && (
                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-medium bg-rose-100 text-rose-700">
                  <span className="w-1.5 h-1.5 rounded-full bg-rose-500" />
                  离线 / 异常
                </span>
              )}
            </div>
            <a
              href="https://developers.home-assistant.io/docs/api/rest/"
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 text-xs text-slate-500 hover:text-sky-600"
            >
              HA REST API 文档
              <ExternalLink className="w-3.5 h-3.5" />
            </a>
          </div>

          <p className="text-xs text-slate-500 leading-relaxed">
            接入本地 Home Assistant 后，可在每条设备管控规则中可选绑定音箱，在即将断网、已断网、即将恢复上网或恢复上网时自动发送语音提醒。
            支持标准 <span className="font-mono">media_player</span>（配合 TTS 引擎）以及小米小爱音箱（<span className="font-mono">xiaomi_home</span> / <span className="font-mono">xiaomi_miot</span>）。
          </p>

          {haMsg && (
            <div
              className={`flex items-start gap-2 px-3.5 py-2.5 rounded-lg text-xs border ${
                haMsg.type === 'ok'
                  ? 'bg-emerald-50 text-emerald-800 border-emerald-200'
                  : 'bg-rose-50 text-rose-800 border-rose-200'
              }`}
            >
              {haMsg.type === 'ok' ? (
                <CheckCircle2 className="w-4 h-4 shrink-0 mt-0.5 text-emerald-600" />
              ) : (
                <AlertCircle className="w-4 h-4 shrink-0 mt-0.5 text-rose-600" />
              )}
              <span>{haMsg.text}</span>
            </div>
          )}

          <form onSubmit={handleSaveHA} className="space-y-4">
            <label className="inline-flex items-center gap-2.5 text-sm font-medium text-slate-800 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={haEnabled}
                disabled={!isAdmin}
                onChange={(e) => setHaEnabled(e.target.checked)}
                className="w-4 h-4 rounded border-slate-300 text-emerald-600 focus:ring-emerald-500"
              />
              启用 Home Assistant 语音通知集成
            </label>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-medium text-slate-700 mb-1.5">
                  Home Assistant 服务地址
                </label>
                <input
                  type="url"
                  value={haBaseUrl}
                  disabled={!isAdmin}
                  onChange={(e) => setHaBaseUrl(e.target.value)}
                  placeholder="例如：http://10.10.10.2:8123"
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono disabled:opacity-60"
                />
              </div>

              <div>
                <label className="flex items-center gap-2 text-xs font-medium text-slate-700 mb-1.5">
                  长期访问令牌（Long-Lived Access Token）
                  {haConfig?.has_token && (
                    <span className="px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-700 text-[11px]">
                      已加密保存
                    </span>
                  )}
                </label>
                <input
                  type="password"
                  value={haToken}
                  disabled={!isAdmin}
                  onChange={(e) => setHaToken(e.target.value)}
                  placeholder={
                    haConfig?.has_token
                      ? '已加密保存（留空则保持原令牌不变）'
                      : '在 HA 个人资料 -> 安全 -> 长期访问令牌中创建'
                  }
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono disabled:opacity-60"
                />
              </div>
            </div>

            <div className="max-w-md">
              <label className="block text-xs font-medium text-slate-700 mb-1.5">
                默认 TTS 引擎（可选，仅标准 media_player 音箱需要）
              </label>
              {haTTSEngines.length > 0 ? (
                <select
                  value={haDefaultTTS}
                  disabled={!isAdmin}
                  onChange={(e) => setHaDefaultTTS(e.target.value)}
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono bg-white disabled:opacity-60"
                >
                  <option value="">自动选择首个可用 TTS 引擎</option>
                  {haTTSEngines.map((eng) => (
                    <option key={eng.id} value={eng.id}>
                      {eng.name} ({eng.id})
                    </option>
                  ))}
                </select>
              ) : (
                <input
                  type="text"
                  value={haDefaultTTS}
                  disabled={!isAdmin}
                  onChange={(e) => setHaDefaultTTS(e.target.value)}
                  placeholder="留空自动识别，例如 tts.edge_tts 或 tts.cloud_say"
                  className="w-full px-3 py-2 border border-slate-300 rounded-lg text-sm font-mono disabled:opacity-60"
                />
              )}
              <p className="text-xs text-slate-400 mt-1">
                点击「测试连接」可自动拉取 HA 中已安装的 TTS 引擎列表；小爱音箱（notify / text / xiaomi_miot）无需配置 TTS。
              </p>
            </div>

            {isAdmin ? (
              <div className="flex flex-wrap items-center gap-2.5 pt-1">
                <button
                  type="button"
                  disabled={haTesting}
                  onClick={handleTestHA}
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-xs font-medium bg-sky-50 text-sky-700 border border-sky-200 hover:bg-sky-100 disabled:opacity-50 cursor-pointer"
                >
                  <PlugZap className="w-3.5 h-3.5" />
                  {haTesting ? '测试连接中...' : '测试连接并发现音箱'}
                </button>
                <button
                  type="submit"
                  disabled={haSaving}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-medium bg-emerald-600 hover:bg-emerald-700 disabled:opacity-50 text-white cursor-pointer"
                >
                  <Save className="w-3.5 h-3.5" />
                  {haSaving ? '保存中...' : '保存配置'}
                </button>
              </div>
            ) : (
              <p className="text-xs text-slate-400">仅超级管理员可修改 Home Assistant 平台接入配置。</p>
            )}
          </form>
        </div>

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
