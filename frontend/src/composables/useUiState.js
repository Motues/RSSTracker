import { reactive, watch } from 'vue'
import { sanitizePrefs } from '../utils/prefs'

// 界面偏好的本地持久化（刷新后保持筛选条件、视图、页码与滚动位置）
const PREFS_KEY = 'rss_ui_prefs_v2'
const SCROLL_KEY = 'rss_scroll_positions_v2'
const MAX_SCROLL_ENTRIES = 60

function readJson(key, fallback) {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return fallback
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' ? parsed : fallback
  } catch (e) {
    return fallback
  }
}

function loadPrefs() {
  const stored = readJson(PREFS_KEY, {})
  return sanitizePrefs(stored)
}

function loadScroll() {
  return readJson(SCROLL_KEY, {})
}

const prefs = reactive(loadPrefs())
const scrollPositions = loadScroll()

watch(
  prefs,
  value => {
    try {
      localStorage.setItem(PREFS_KEY, JSON.stringify(value))
    } catch (e) { /* 忽略写入失败（隐私模式等） */ }
  },
  { deep: true }
)

let scrollSaveTimer = null

function persistScroll() {
  clearTimeout(scrollSaveTimer)
  scrollSaveTimer = setTimeout(() => {
    const keys = Object.keys(scrollPositions)
    // 只保留最近的若干条，避免无限增长
    if (keys.length > MAX_SCROLL_ENTRIES) {
      keys.slice(0, keys.length - MAX_SCROLL_ENTRIES).forEach(key => delete scrollPositions[key])
    }
    try {
      localStorage.setItem(SCROLL_KEY, JSON.stringify(scrollPositions))
    } catch (e) { /* 忽略 */ }
  }, 300)
}

export function useUiState() {
  const saveScroll = (key, top) => {
    if (!key) return
    if (top <= 0) {
      delete scrollPositions[key]
    } else {
      scrollPositions[key] = top
    }
    persistScroll()
  }

  const getScroll = key => (key ? scrollPositions[key] || 0 : 0)

  const resetPaging = () => {
    prefs.page = 1
    prefs.pageCursors = []
  }

  return { prefs, saveScroll, getScroll, resetPaging }
}
