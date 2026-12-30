import { ref } from 'vue'
import {
  sanitizeAccent,
  sanitizeDensity,
} from '../utils/appearance'

const ACCENT_STORAGE_KEY = 'rss_accent'
const DENSITY_STORAGE_KEY = 'rss_density'

// 访问 window.localStorage；隐私模式或受限环境下可能抛错，统一按不可用处理。
function getStorage() {
  try {
    if (typeof window !== 'undefined' && window.localStorage) return window.localStorage
  } catch (e) {
    // 隐私模式等场景下访问 localStorage 可能抛错，按不可用处理
  }
  return null
}

function readStored(key) {
  try {
    return getStorage()?.getItem(key) ?? null
  } catch (e) {
    // 隐私模式等场景下无法读取 localStorage，按默认值处理
    return null
  }
}

function writeStored(key, value) {
  try {
    getStorage()?.setItem(key, value)
  } catch (e) {
    // 隐私模式等场景下忽略写入失败
  }
}

// 单例响应式状态：主题色与列表密度全局共享
const accent = ref(sanitizeAccent(readStored(ACCENT_STORAGE_KEY)))
const density = ref(sanitizeDensity(readStored(DENSITY_STORAGE_KEY)))

function apply() {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  root.setAttribute('data-accent', accent.value)
  root.setAttribute('data-density', density.value)
}

function setAccent(value) {
  accent.value = sanitizeAccent(value)
  writeStored(ACCENT_STORAGE_KEY, accent.value)
  apply()
}

function setDensity(value) {
  density.value = sanitizeDensity(value)
  writeStored(DENSITY_STORAGE_KEY, density.value)
  apply()
}

// 模块加载时立即应用，避免首屏闪一下默认外观
apply()

export function useAppearance() {
  return { accent, density, setAccent, setDensity }
}
