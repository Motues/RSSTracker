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
}

export const maintenanceApi = {
  fetchAll: () => api.get('/api/fetch', { timeout: FETCH_TIMEOUT }),
  cleanup: (days, scope, vacuum = false) => api.post('/api/maintenance/cleanup', null, {
    params: vacuum ? { days, scope, vacuum: 'true' } : { days, scope },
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
