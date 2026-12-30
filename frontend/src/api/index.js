import axios from 'axios'
import { hasTranslation, t } from '../i18n'

const api = axios.create({
  baseURL: window.location.origin,
  timeout: 30000,
})

api.interceptors.request.use(config => {
  const token = localStorage.getItem('rss_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

api.interceptors.response.use(
  res => res,
  err => {
    if (err.response && err.response.status === 401) {
      localStorage.removeItem('rss_token')
      localStorage.removeItem('rss_default_credentials')
      window.location.hash = '#/login'
    }
    return Promise.reject(err)
  }
)

// 后端返回 message_key 时优先用本地字典翻译；旧字段 message 仅作为兼容兜底。
export const apiMessage = (payload, fallbackKey = 'errors.operationFailed', fallbackParams = {}) => {
  if (payload?.message_key && hasTranslation(payload.message_key, payload.message_params || {})) {
    return t(payload.message_key, payload.message_params || {})
  }
  if (payload?.message) return payload.message
  return t(fallbackKey, fallbackParams)
}

// 统一提取后端返回的错误信息
export const errMsg = (error, fallback) => {
  const payload = error?.response?.data
  if (payload?.message_key && hasTranslation(payload.message_key, payload.message_params || {})) {
    return t(payload.message_key, payload.message_params || {})
  }
  if (payload?.message) return payload.message
  return fallback || t('errors.operationFailed')
}

// 手动刷新会同步等待所有订阅抓取完成，需要更长的超时
const FETCH_TIMEOUT = 240000

export const feedsApi = {
  list: () => api.get('/api/feeds'),
  status: (config) => api.get('/api/feeds/status', config),
  add: (url) => api.post('/api/feeds', { url }, { timeout: 120000 }),
  update: (id, payload) => api.put(`/api/feeds/${id}`, payload, { timeout: 120000 }),
  remove: (id) => api.delete(`/api/feeds/${id}`),
  batch: (payload) => api.post('/api/feeds/batch', payload, { timeout: FETCH_TIMEOUT }),
  reorder: (items) => api.post('/api/feeds/reorder', { items }),
  suggest: (id) => api.get(`/api/feeds/${id}/suggest`),
  applySuggest: (id) => api.post(`/api/feeds/${id}/apply-suggest`),
  diagnostics: (id) => api.get(`/api/feeds/${id}/diagnostics`),
  test: (id) => api.post(`/api/feeds/${id}/test`, null, { timeout: 60000 }),
  reprobe: (id) => api.post(`/api/feeds/${id}/reprobe`, null, { timeout: 120000 }),
  resetFailures: (id) => api.post(`/api/feeds/${id}/reset-failures`),
  previewOpml: (formData) =>
    api.post('/api/feeds/import/preview', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000,
    }),
  importOpml: (formData) =>
    api.post('/api/feeds/import', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000,
    }),
}

// 侧边栏初始化/轮询用：一次请求同时返回 feeds 与 folders
export const overviewApi = {
  get: (config) => api.get('/api/overview', config),
}

export const foldersApi = {
  list: () => api.get('/api/folders'),
  create: (name) => api.post('/api/folders', { name }),
  update: (id, payload) => api.put(`/api/folders/${id}`, payload),
  remove: (id, withFeeds = false) =>
    api.delete(`/api/folders/${id}`, { params: { with_feeds: withFeeds } }),
  reorder: (ids) => api.post('/api/folders/reorder', { ids }),
}

export const articlesApi = {
  list: (params, config = {}) => api.get('/api/articles', { ...config, params }),
  markRead: (id) => api.patch(`/api/articles/${id}/read`),
  markUnread: (id) => api.patch(`/api/articles/${id}/unread`),
  star: (id) => api.patch(`/api/articles/${id}/star`),
  unstar: (id) => api.patch(`/api/articles/${id}/unstar`),
  markAllRead: (params) => api.post('/api/articles/mark-all-read', null, { params }),
  batch: (payload) => api.post('/api/articles/batch', payload),
  markAboveRead: (articleId, params) => api.post('/api/articles/mark-above-read', { article_id: articleId }, { params }),
  undo: (token) => api.post('/api/articles/undo', { token }),
}

export const maintenanceApi = {
  fetchAll: () => api.get('/api/fetch', { timeout: FETCH_TIMEOUT }),
  startFetch: (payload = {}) => api.post('/api/fetch', payload),
  currentFetchJob: () => api.get('/api/fetch/current'),
  fetchJobs: () => api.get('/api/fetch/jobs'),
  fetchJob: (id) => api.get(`/api/fetch/jobs/${id}`),
  retryFetchJob: (id) => api.post(`/api/fetch/jobs/${id}/retry`),
  cleanup: (days, scope, vacuum = false) => api.post('/api/maintenance/cleanup', null, {
    params: {
      ...(days === undefined ? {} : { days }),
      ...(scope === undefined ? {} : { scope }),
      ...(vacuum ? { vacuum: 'true' } : {}),
    },
  }),
}

export const settingsApi = {
  get: () => api.get('/api/settings'),
  update: (payload) => api.put('/api/settings', payload),
}

export const accountApi = {
  get: () => api.get('/api/account'),
  update: (payload) => api.put('/api/account', payload),
  logoutAll: () => api.post('/api/account/logout-all'),
}

export const rulesApi = {
  list: () => api.get('/api/rules'),
  create: (payload) => api.post('/api/rules', payload),
  update: (id, payload) => api.put(`/api/rules/${id}`, payload),
  remove: (id) => api.delete(`/api/rules/${id}`),
  apply: (id) => api.post(`/api/rules/${id}/apply`),
}

export const savedFiltersApi = {
  list: () => api.get('/api/saved-filters'),
  create: (payload) => api.post('/api/saved-filters', payload),
  update: (id, payload) => api.put(`/api/saved-filters/${id}`, payload),
  remove: (id) => api.delete(`/api/saved-filters/${id}`),
}

export const tokensApi = {
  list: () => api.get('/api/tokens'),
  create: (payload) => api.post('/api/tokens', payload),
  remove: (id) => api.delete(`/api/tokens/${id}`),
}

export const backupApi = {
  export: () => api.get('/api/backup/export'),
  import: (formData) =>
    api.post('/api/backup/import', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000,
    }),
}

// 打开刷新任务 SSE 流（fetch 才能携带 Authorization 头），返回可中止的控制器
export const openFetchJobStream = async (jobId, onEvent, onDone, signal) => {
  const token = localStorage.getItem('rss_token')
  const res = await fetch(`/api/fetch/jobs/${encodeURIComponent(jobId)}/events`, {
    headers: token ? { Authorization: `Bearer ${token}` } : {},
    signal,
  })
  if (!res.ok || !res.body) throw new Error('sse unavailable')
  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    let idx = buffer.indexOf('\n\n')
    while (idx >= 0) {
      const raw = buffer.slice(0, idx)
      buffer = buffer.slice(idx + 2)
      const dataLine = raw.split('\n').find(line => line.startsWith('data:'))
      if (dataLine) {
        try {
          const job = JSON.parse(dataLine.slice(5).trim())
          onEvent?.(job)
        } catch (e) { /* 忽略无法解析的心跳/注释 */ }
      }
      idx = buffer.indexOf('\n\n')
    }
  }
  onDone?.()
}

// 导出 OPML 需要带 Token，因此用 fetch 拿 Blob 再触发下载
export const downloadOpml = async () => {
  const token = localStorage.getItem('rss_token')
  const res = await fetch('/api/feeds/export', {
    headers: token ? { Authorization: `Bearer ${token}` } : {},
  })
  if (!res.ok) throw new Error(t('errors.exportFailed'))
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'rss-subscriptions.opml'
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}

export default api
