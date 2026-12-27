import { ref } from 'vue'
import zhCN from './locales/zh-CN'
import enUS from './locales/en-US'

export const LOCALE_STORAGE_KEY = 'rss_locale'
export const DEFAULT_LOCALE = 'zh-CN'
export const FALLBACK_LOCALE = 'zh-CN'

// 新增语言时：添加字典文件、在这里登记并补充 SUPPORTED_LOCALES 即可。
export const SUPPORTED_LOCALES = [
  { code: 'zh-CN', label: '简体中文' },
  { code: 'en-US', label: 'English' },
]

const catalogs = {
  'zh-CN': zhCN,
  'en-US': enUS,
}
const localeCodes = SUPPORTED_LOCALES.map(item => item.code)
const flattened = new Map()
const pluralRules = new Map()
const warned = new Set()

function flatten(source, prefix = '', target = {}) {
  Object.entries(source || {}).forEach(([key, value]) => {
    const path = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      flatten(value, path, target)
    } else if (typeof value === 'string') {
      target[path] = value
    }
  })
  return target
}

function catalog(code) {
  if (!flattened.has(code)) flattened.set(code, flatten(catalogs[code]))
  return flattened.get(code)
}

function readStoredLocale() {
  try {
    const value = localStorage.getItem(LOCALE_STORAGE_KEY)
    return localeCodes.includes(value) ? value : null
  } catch (e) {
    return null
  }
}

function applyHtmlLang(code) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = code
  }
}

const initialLocale = readStoredLocale() || DEFAULT_LOCALE
export const locale = ref(initialLocale)
applyHtmlLang(initialLocale)

function pluralCategory(code, count) {
  if (!pluralRules.has(code)) {
    try {
      pluralRules.set(code, new Intl.PluralRules(code))
    } catch (e) {
      pluralRules.set(code, null)
    }
  }
  const rules = pluralRules.get(code)
  if (rules) return rules.select(count)
  return Number(count) === 1 ? 'one' : 'other'
}

function hasOwn(object, key) {
  return Object.prototype.hasOwnProperty.call(object, key)
}

function resolve(code, key, params) {
  const dict = catalog(code)
  if (params && params.count !== undefined && params.count !== null) {
    const count = Number(params.count)
    if (Number.isFinite(count)) {
      const categoryKey = `${key}.${pluralCategory(code, count)}`
      if (hasOwn(dict, categoryKey)) return dict[categoryKey]
      if (hasOwn(dict, `${key}.other`)) return dict[`${key}.other`]
    }
  }
  if (hasOwn(dict, key)) return dict[key]
  return undefined
}

function interpolate(template, params) {
  if (typeof template !== 'string') return ''
  return template.replace(/\{(\w+)\}/g, (match, name) => {
    const value = params ? params[name] : undefined
    return value === undefined || value === null ? match : String(value)
  })
}

export function hasTranslation(key, params = {}) {
  if (resolve(locale.value, key, params) !== undefined) return true
  return locale.value !== FALLBACK_LOCALE && resolve(FALLBACK_LOCALE, key, params) !== undefined
}

export function t(key, params = {}, fallback) {
  let template = resolve(locale.value, key, params)
  if (template === undefined && locale.value !== FALLBACK_LOCALE) {
    template = resolve(FALLBACK_LOCALE, key, params)
  }
  if (template !== undefined) return interpolate(template, params)
  if (import.meta.env?.DEV && !warned.has(key)) {
    warned.add(key)
    console.warn(`[i18n] Missing translation for "${key}"`)
  }
  return fallback !== undefined ? interpolate(fallback, params) : key
}

export function setLocale(code) {
  if (!localeCodes.includes(code)) return false
  locale.value = code
  applyHtmlLang(code)
  try {
    localStorage.setItem(LOCALE_STORAGE_KEY, code)
  } catch (e) { /* 隐私模式等场景下忽略写入失败 */ }
  return true
}

export function cycleLocale() {
  const index = localeCodes.indexOf(locale.value)
  return setLocale(localeCodes[(index + 1) % localeCodes.length])
}

const i18n = {
  install(app) {
    app.config.globalProperties.$t = t
    app.config.globalProperties.$locale = locale
  },
}

export function useI18n() {
  return {
    locale,
    t,
    setLocale,
    cycleLocale,
    hasTranslation,
    supportedLocales: SUPPORTED_LOCALES,
  }
}

export default i18n
