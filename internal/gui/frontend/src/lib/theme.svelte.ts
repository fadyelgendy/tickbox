// Light or dark: follows the system unless the user picks one.
export type ThemeMode = 'system' | 'light' | 'dark'

const stored = localStorage.getItem('tickbox-theme') as ThemeMode | null

export const theme = $state({ mode: (stored ?? 'system') as ThemeMode })

const media = window.matchMedia('(prefers-color-scheme: light)')
media.addEventListener('change', () => applyTheme())

export function applyTheme(mode: ThemeMode = theme.mode) {
  const light = mode === 'light' || (mode === 'system' && media.matches)
  document.documentElement.dataset.theme = light ? 'light' : 'dark'
}

export function cycleTheme() {
  const order: ThemeMode[] = ['system', 'light', 'dark']
  theme.mode = order[(order.indexOf(theme.mode) + 1) % order.length]
  localStorage.setItem('tickbox-theme', theme.mode)
}
