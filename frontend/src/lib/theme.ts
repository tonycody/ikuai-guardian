export type ThemeMode = 'light' | 'dark' | 'system'

const THEME_KEY = 'ig_theme_mode'

export function getStoredTheme(): ThemeMode {
  const v = localStorage.getItem(THEME_KEY)
  if (v === 'light' || v === 'dark' || v === 'system') return v
  return 'system'
}

export function resolveDark(mode: ThemeMode): boolean {
  if (mode === 'dark') return true
  if (mode === 'light') return false
  return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches
}

export function applyTheme(mode: ThemeMode) {
  localStorage.setItem(THEME_KEY, mode)
  const isDark = resolveDark(mode)
  document.documentElement.classList.toggle('dark', isDark)
}

export function initThemeListener(): () => void {
  applyTheme(getStoredTheme())
  if (!window.matchMedia) return () => {}
  const mq = window.matchMedia('(prefers-color-scheme: dark)')
  const handler = () => {
    if (getStoredTheme() === 'system') {
      applyTheme('system')
    }
  }
  mq.addEventListener('change', handler)
  return () => mq.removeEventListener('change', handler)
}
