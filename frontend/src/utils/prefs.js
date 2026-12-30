// 界面偏好的默认值与严格校验（纯函数，便于单测）
export const UI_PREFS_DEFAULTS = {
  viewMode: 'card',      // card | compact | title
  sortOrder: 'desc',     // desc | asc
  timeRange: 'all',      // all | today | 3d | 7d
  filterStatus: 'unread',// unread | all | read
  starredOnly: false,
  grouped: false,        // 按订阅源分组展示
  pageSize: 10,
  page: 1,
  // 游标分页：pageCursors[i] 是第 i+1 页末尾的游标（第 1 页没有游标）。
  // 与 page 一起持久化，刷新后才能回到原来的页码。
  pageCursors: [],
  selectedFeedId: null,
  selectedFolderId: null,
  keyword: '',
}

export const PAGE_SIZE_OPTIONS = [10, 20, 50, 100]
export const MAX_PREF_PAGE = 1000
export const MAX_PAGE_CURSORS = 200
export const MAX_CURSOR_LENGTH = 4096
export const MAX_KEYWORD_LENGTH = 200

const VIEW_MODES = ['card', 'compact', 'title']
const SORT_ORDERS = ['desc', 'asc']
const TIME_RANGES = ['all', 'today', '3d', '7d']
const FILTER_STATUSES = ['unread', 'all', 'read']

const isPositiveId = value => Number.isInteger(value) && value > 0

// 第 page 页需要 pageCursors[1..page-1] 全部为非空字符串才能到达
export const isCursorChainValid = (page, pageCursors) => {
  if (!Number.isInteger(page) || page < 1) return false
  if (page === 1) return true
  if (!Array.isArray(pageCursors)) return false
  for (let i = 1; i < page; i++) {
    if (typeof pageCursors[i] !== 'string' || !pageCursors[i]) return false
  }
  return true
}

export function sanitizePrefs(stored) {
  const source = stored && typeof stored === 'object' && !Array.isArray(stored) ? stored : {}
  const prefs = { ...UI_PREFS_DEFAULTS, pageCursors: [] }

  if (VIEW_MODES.includes(source.viewMode)) prefs.viewMode = source.viewMode
  if (SORT_ORDERS.includes(source.sortOrder)) prefs.sortOrder = source.sortOrder
  if (TIME_RANGES.includes(source.timeRange)) prefs.timeRange = source.timeRange
  if (FILTER_STATUSES.includes(source.filterStatus)) prefs.filterStatus = source.filterStatus
  if (typeof source.starredOnly === 'boolean') prefs.starredOnly = source.starredOnly
  if (typeof source.grouped === 'boolean') prefs.grouped = source.grouped
  if (PAGE_SIZE_OPTIONS.includes(source.pageSize)) prefs.pageSize = source.pageSize

  const pageValid = Number.isInteger(source.page) && source.page >= 1 && source.page <= MAX_PREF_PAGE
  if (pageValid) prefs.page = source.page

  if (Array.isArray(source.pageCursors)) {
    prefs.pageCursors = source.pageCursors
      .slice(0, MAX_PAGE_CURSORS)
      .map(item => (typeof item === 'string' && item.length <= MAX_CURSOR_LENGTH ? item : ''))
  }

  if (source.selectedFeedId === null || isPositiveId(source.selectedFeedId)) prefs.selectedFeedId = source.selectedFeedId
  if (source.selectedFolderId === null || isPositiveId(source.selectedFolderId)) prefs.selectedFolderId = source.selectedFolderId
  if (typeof source.keyword === 'string') prefs.keyword = source.keyword.slice(0, MAX_KEYWORD_LENGTH)

  // 页码来自旧缓存或游标链已失效时，回退到第一页并清空游标链
  const pageProvided = source.page !== undefined
  if ((pageProvided && !pageValid) || !isCursorChainValid(prefs.page, prefs.pageCursors)) {
    prefs.page = 1
    prefs.pageCursors = []
  }

  return prefs
}
