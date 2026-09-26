import { reactive, watch } from 'vue'

// 界面偏好的本地持久化（刷新后保持筛选条件、视图、页码与滚动位置）
const PREFS_KEY = 'rss_ui_prefs_v2'
const SCROLL_KEY = 'rss_scroll_positions_v2'
const MAX_SCROLL_ENTRIES = 60

const defaults = {
  viewMode: 'card',      // card | compact | title
  sortOrder: 'desc',     // desc | asc
  timeRange: 'all',      // all | today | 3d | 7d
  filterStatus: 'unread',// unread | all | read
  starredOnly: false,
  grouped: false,        // 按订阅源分组展示
  pageSize: 10,
  page: 1,
  selectedFeedId: null,
  selectedFolderId: null,
  keyword: '',
}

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
  const merged = { ...defaults }
  Object.keys(defaults).forEach(key => {
    if (stored[key] !== undefined && stored[key] !== null && typeof stored[key] === typeof defaults[key]) {
      merged[key] = stored[key]
    }
  })
  return merged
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
  }

  return { prefs, saveScroll, getScroll, resetPaging }
}
