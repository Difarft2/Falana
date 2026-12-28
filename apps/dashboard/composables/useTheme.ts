import { sanitizeThemeMode } from '~/utils/previewLogic'

export type ThemeMode = 'light' | 'dark'

const THEME_KEY = 'fala_theme'

export function useTheme() {
  const theme = useState<ThemeMode>('fala-theme-mode', () => 'light')
  const initialized = useState<boolean>('fala-theme-initialized', () => false)

  function applyDomTheme(mode: ThemeMode): void {
    if (typeof document === 'undefined') return
    const root = document.documentElement
    if (mode === 'dark') {
      root.classList.add('dark')
    } else {
      root.classList.remove('dark')
    }
  }

  function initTheme(): void {
    if (typeof window === 'undefined') return
    if (initialized.value) {
      applyDomTheme(theme.value)
      return
    }

    let saved: string | null = null
    try {
      saved = window.localStorage.getItem(THEME_KEY)
    } catch {
      saved = null
    }

    const prefersDark =
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-color-scheme: dark)').matches

    const resolved = sanitizeThemeMode(saved, prefersDark)
    theme.value = resolved
    initialized.value = true
    applyDomTheme(resolved)
  }

  function setTheme(mode: ThemeMode): void {
    theme.value = mode
    initialized.value = true
    applyDomTheme(mode)
    if (typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(THEME_KEY, mode)
      } catch {
        // Ignore browser storage restriction errors
      }
    }
  }

  function toggleTheme(): void {
    setTheme(theme.value === 'dark' ? 'light' : 'dark')
  }

  return {
    theme,
    isDark: computed(() => theme.value === 'dark'),
    initTheme,
    setTheme,
    toggleTheme,
  }
}
