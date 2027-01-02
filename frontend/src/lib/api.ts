const TOKEN_KEY = 'ig_access_token'
const SAVED_CREDS_KEY = 'ig_saved_creds'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY) || sessionStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string, persist = true) {
  if (persist) {
    localStorage.setItem(TOKEN_KEY, token)
    sessionStorage.removeItem(TOKEN_KEY)
  } else {
    sessionStorage.setItem(TOKEN_KEY, token)
    localStorage.removeItem(TOKEN_KEY)
  }
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY)
  sessionStorage.removeItem(TOKEN_KEY)
}

export function saveRememberedCreds(username: string, password: string) {
  try {
    const encoded = btoa(unescape(encodeURIComponent(JSON.stringify({ u: username, p: password }))))
    localStorage.setItem(SAVED_CREDS_KEY, encoded)
  } catch {
    // ignore storage quota errors
  }
}

export function loadRememberedCreds(): { username: string; password: string } | null {
  try {
    const raw = localStorage.getItem(SAVED_CREDS_KEY)
    if (!raw) return null
    const parsed = JSON.parse(decodeURIComponent(escape(atob(raw)))) as { u?: string; p?: string }
    if (parsed.u) {
      return { username: parsed.u, password: parsed.p || '' }
    }
    return null
  } catch {
    return null
  }
}

export function clearRememberedCreds() {
  localStorage.removeItem(SAVED_CREDS_KEY)
}

export class ApiError extends Error {
  status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export interface ApiResponse<T> {
  code: number
  message: string
  data: T
}

export async function apiRequest<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers || {})
  headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }

  const resp = await fetch(`/api/v1${path}`, { ...options, headers })
  const payload = (await resp.json().catch(() => null)) as ApiResponse<T> | null

  if (!resp.ok || !payload || payload.code !== 0) {
    if (resp.status === 401) {
      clearToken()
    }
    throw new ApiError(payload?.message || `请求失败 (HTTP ${resp.status})`, resp.status)
  }
  return payload.data
}

export interface UserInfo {
  id: number
  username: string
  role: 'super_admin' | 'parent' | 'viewer'
  enabled: boolean
  last_login_at?: string
}

export interface RouterConfig {
  id: number
  name: string
  base_url: string
  has_token: boolean
  is_default: boolean
  status: string
}

export interface HealthInfo {
  status: string
  service: string
  version: string
  server_time: string
}

export interface DiscoveredClient {
  ip_addr: string
  mac: string
  hostname: string
  interface: string
  client_type: string
  comment: string
  upload: number
  download: number
  is_online: boolean
  already_managed: boolean
}

export interface NotifySpeakerTarget {
  entity_id: string
  entity_name?: string
  speak_mode?: string
}

export interface PolicyNotifyConfig {
  enabled: boolean
  speakers?: NotifySpeakerTarget[]
  entity_id?: string
  entity_name?: string
  speak_mode?: string
  tts_entity?: string
  advance_minutes: number
  notify_before_block: boolean
  notify_on_block: boolean
  notify_before_unblock: boolean
  notify_on_unblock: boolean
  notify_on_manual?: boolean
  notify_on_rule_change?: boolean
  template_before_block?: string
  template_on_block?: string
  template_before_unblock?: string
  template_on_unblock?: string
}

export interface HomeAssistantConfig {
  id: number
  enabled: boolean
  base_url: string
  has_token: boolean
  default_tts_entity: string
  status: 'unknown' | 'online' | 'offline' | string
  last_checked_at?: string
  last_error?: string
}

export interface HASpeakerEntity {
  entity_id: string
  name: string
  domain: string
  state: string
  is_offline: boolean
  speak_mode: string
  platform_hint: string
}

export interface HATTSEngine {
  id: string
  name: string
  kind: 'entity' | 'service'
}

export interface HADiscoveryResult {
  enabled: boolean
  default_tts_entity: string
  speakers: HASpeakerEntity[]
  tts_engines: HATTSEngine[]
}

export interface WatchRestConfig {
  action_mode: 'allow' | 'block'
  apply_workday: boolean
  apply_holiday: boolean
  apply_custom_range: boolean
  date_start?: string
  date_end?: string
  all_day: boolean
  start_time?: string
  end_time?: string
  cycle_enabled: boolean
  watch_limit_min: number
  rest_duration_min: number
  active_threshold_kbps: number
  notification?: PolicyNotifyConfig
  // 旧版兼容字段
  date_scope?: string
  block_workdays?: boolean
  holiday_all_day?: boolean
  holiday_start?: string
  holiday_end?: string
}

export interface WatchRestState {
  id: number
  policy_id: number
  device_id: number
  state: 'idle' | 'watching' | 'paused' | 'resting' | 'blocked_window'
  accumulated_watch_sec: number
  accumulated_idle_sec: number
  rest_until?: string
  last_active: boolean
  last_traffic_bps: number
}

export interface HolidayOverride {
  id: number
  date: string
  year: number
  day_type: 'holiday' | 'workday'
  source: 'auto' | 'manual'
  note: string
}

export interface PolicyLiveStatus {
  current_state:
    | 'blocked'
    | 'resting'
    | 'allowed_watching'
    | 'allowed_paused'
    | 'allowed_idle'
    | 'paused_policy'
    | 'paused_device'
    | 'manual_allow'
    | 'manual_block'
  current_label: string
  next_action_label: string
  next_trigger_at?: string
}

export interface ControlPolicy {
  id: number
  router_id: number
  device_id: number
  name: string
  policy_type: 'block' | 'qos' | 'watch_rest'
  interface: string
  upload_kbps: number
  download_kbps: number
  schedule_type: 'always' | 'weekly' | 'date'
  weekdays: string
  start_time: string
  end_time: string
  enabled: boolean
  ikuai_rule_id: string
  ikuai_tagname: string
  sync_status: 'synced' | 'pending' | 'failed'
  sync_error: string
  extra_config?: string
  watch_rest_state?: WatchRestState
  live_status?: PolicyLiveStatus
}

export interface ManagedDevice {
  id: number
  router_id: number
  router_name?: string
  router_base_url?: string
  mac: string
  alias: string
  hostname: string
  last_ip: string
  device_type: string
  enabled: boolean
  manual_mode?: 'auto' | 'allow' | 'block'
  is_protected: boolean
  is_online: boolean
  policies?: ControlPolicy[]
}

export interface ActivityLog {
  id: number
  category: 'operation' | 'execution'
  user_id: number
  username: string
  client_ip?: string
  router_id?: number
  device_id?: number
  device_name?: string
  action: string
  target_type: string
  target_id: string
  detail: string
  next_trigger_at?: string
  next_trigger_desc?: string
  status: string
  created_at: string
}
