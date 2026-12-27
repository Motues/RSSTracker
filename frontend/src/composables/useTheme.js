import { ref, computed } from 'vue'
import { t } from '../i18n'

const STORAGE_KEY = 'rss_theme'
const media = window.matchMedia('(prefers-color-scheme: dark)')

function readStored() {
  const value = localStorage.getItem(STORAGE_KEY)
  return value === 'light' || value === 'dark' ? value : 'system'
}

const theme = ref(readStored())

const resolved = computed(() => {
  if (theme.value === 'system') return media.matches ? 'dark' : 'light'
  return theme.value
})

function apply() {
  const dark = resolved.value === 'dark'
  document.documentElement.classList.toggle('dark', dark)
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
}

function setTheme(value) {
  theme.value = value === 'light' || value === 'dark' ? value : 'system'
  localStorage.setItem(STORAGE_KEY, theme.value)
  apply()
}

// 跟随系统 → 暗色 → 亮色 → 跟随系统（从系统模式点一下必定切换到暗色，视觉上有反馈）
function cycleTheme() {
  const order = { system: 'dark', dark: 'light', light: 'system' }
  setTheme(order[theme.value] || 'dark')
}

const themeLabel = computed(() =>
  ({ light: t('theme.light'), dark: t('theme.dark'), system: t('theme.system') }[theme.value] || t('theme.system'))
)
const themeIcon = computed(() => ({ light: 'ph-sun', dark: 'ph-moon', system: 'ph-circle-half' }[theme.value] || 'ph-circle-half'))

media.addEventListener('change', () => {
  if (theme.value === 'system') apply()
})

apply()

export function useTheme() {
  return { theme, resolved, setTheme, cycleTheme, themeLabel, themeIcon, isDark: computed(() => resolved.value === 'dark') }
}
