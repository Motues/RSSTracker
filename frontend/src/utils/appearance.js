// 外观偏好（主题色 / 列表密度）的选项与纯校验函数，便于单测。
export const ACCENT_OPTIONS = ['orange', 'blue', 'green', 'purple', 'rose', 'teal']
export const DENSITY_OPTIONS = ['comfortable', 'compact']

export const DEFAULT_ACCENT = 'orange'
export const DEFAULT_DENSITY = 'comfortable'

const ACCENT_SET = new Set(ACCENT_OPTIONS)
const DENSITY_SET = new Set(DENSITY_OPTIONS)

export function sanitizeAccent(value) {
  return ACCENT_SET.has(value) ? value : DEFAULT_ACCENT
}

export function sanitizeDensity(value) {
  return DENSITY_SET.has(value) ? value : DEFAULT_DENSITY
}
