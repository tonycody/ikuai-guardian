const TOKEN_KEY = 'ig_access_token'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string) {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY)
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
    throw new Error(payload?.message || `请求失败 (HTTP ${resp.status})`)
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

export interface ControlPolicy {
  id: number
  router_id: number
  device_id: number
  name: string
  policy_type: 'block' | 'qos'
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
}

export interface ManagedDevice {
  id: number
  router_id: number
  router_name?: string
  mac: string
  alias: string
  hostname: string
  last_ip: string
  device_type: string
  is_protected: boolean
  is_online: boolean
  policies?: ControlPolicy[]
}
