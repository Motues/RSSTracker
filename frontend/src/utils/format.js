// 通用格式化工具
import { t } from '../i18n'

export const stripHtml = html => {
  if (!html) return ''
  const tmp = document.createElement('DIV')
  tmp.innerHTML = html
  const text = tmp.textContent || tmp.innerText || ''
  return text.replace(/\s+/g, ' ').trim()
}

const two = n => String(n).padStart(2, '0')

export const formatDate = value => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())}`
}

export const formatDateTime = value => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return `${formatDate(date)} ${two(date.getHours())}:${two(date.getMinutes())}`
}

// 相对时间：刚刚 / 5 分钟前 / 3 小时前 / 2 天前 / 具体日期
export const relativeTime = value => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const diff = Date.now() - date.getTime()
  if (diff < 0) return formatDate(date)
  const minutes = Math.floor(diff / 60000)
  if (minutes < 1) return t('time.justNow')
  if (minutes < 60) return t('time.minutesAgo', { count: minutes })
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t('time.hoursAgo', { count: hours })
  const days = Math.floor(hours / 24)
  if (days < 7) return t('time.daysAgo', { count: days })
  return formatDate(date)
}

export const formatDuration = ms => {
  if (!ms || ms <= 0) return '-'
  if (ms < 1000) return `${ms} ms`
  return `${(ms / 1000).toFixed(1)} s`
}

export const formatCount = n => {
  if (n === null || n === undefined) return '0'
  return String(n)
}

// 只允许 http/https 外链，避免 javascript: / data: 等协议被执行
export const isSafeExternalUrl = url => {
  if (typeof url !== 'string') return false
  const trimmed = url.trim()
  if (!trimmed) return false
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch (e) {
    return false
  }
}

// 触发一次不带 Referer 的新标签页跳转；非法协议不跳转
export const openExternal = url => {
  if (!isSafeExternalUrl(url)) return false
  const a = document.createElement('a')
  a.href = url.trim()
  a.target = '_blank'
  a.rel = 'noreferrer noopener'
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  return true
}
