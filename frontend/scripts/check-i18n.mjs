#!/usr/bin/env node
// 校验中英文字典：逻辑 key 对齐、复数形式完整、占位符一致，并检查源码里引用到的 key 是否存在。
// 用法：node scripts/check-i18n.mjs
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

import zhCN from '../src/i18n/locales/zh-CN.js'
import enUS from '../src/i18n/locales/en-US.js'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(__dirname, '..', '..')
const catalogs = { 'zh-CN': zhCN, 'en-US': enUS }
const LOCALE_CODES = Object.keys(catalogs)
const PLURAL_SUFFIXES = new Set(['zero', 'one', 'two', 'few', 'many', 'other'])
const NAMESPACES = 'common|theme|login|sidebar|header|timeRange|time|dashboard|toast|folderModal|addFeed|editFeed|feedRow|article|batch|settings|status|errors|api|shortcuts|rules|savedFilters|opmlPreview|articleBatch'

function flatten(source, prefix = '', target = {}) {
  for (const [key, value] of Object.entries(source || {})) {
    const full = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object' && !Array.isArray(value)) flatten(value, full, target)
    else if (typeof value === 'string') target[full] = value
  }
  return target
}

function logicalKey(key) {
  const index = key.lastIndexOf('.')
  if (index < 0) return key
  const suffix = key.slice(index + 1)
  return PLURAL_SUFFIXES.has(suffix) ? key.slice(0, index) : key
}

function placeholders(text) {
  return [...new Set([...text.matchAll(/\{(\w+)\}/g)].map(match => match[1]))].sort()
}

const flat = Object.fromEntries(Object.entries(catalogs).map(([code, dict]) => [code, flatten(dict)]))
const errors = []
const groups = {}

for (const [code, dict] of Object.entries(flat)) {
  for (const [key, text] of Object.entries(dict)) {
    const base = logicalKey(key)
    if (!groups[base]) groups[base] = { hasBase: new Set(), variants: new Map(), texts: {} }
    const group = groups[base]
    if (key === base) group.hasBase.add(code)
    else {
      if (!group.variants.has(code)) group.variants.set(code, new Set())
      group.variants.get(code).add(key.slice(base.length + 1))
    }
    if (!group.texts[code]) group.texts[code] = []
    group.texts[code].push(text)
  }
}

for (const [base, group] of Object.entries(groups)) {
  const hasPlural = group.variants.size > 0
  for (const code of LOCALE_CODES) {
    const hasBase = group.hasBase.has(code)
    const categories = group.variants.get(code) || new Set()
    if (hasBase && categories.size > 0) {
      errors.push(`[${code}] "${base}" 同时存在普通文案和复数变体`)
    }
    if (!hasBase && categories.size === 0) {
      errors.push(`[${code}] 缺少文案 "${base}"`)
    }
    if (categories.size > 0 && !categories.has('other')) {
      errors.push(`[${code}] 复数文案 "${base}" 需要包含 other 形式`)
    }
  }
  if (!hasPlural) continue

  const placeholderSets = {}
  for (const code of LOCALE_CODES) {
    const values = [...new Set(group.texts[code])].flatMap(placeholders).filter(name => name !== 'count')
    placeholderSets[code] = [...new Set(values)].sort().join(',')
  }
  if (new Set(Object.values(placeholderSets)).size > 1) {
    errors.push(`"${base}" 的占位符不一致：${Object.entries(placeholderSets).map(([code, value]) => `${code}=[${value}]`).join('；')}`)
  }
}

function walk(directory, extensions) {
  const output = []
  if (!fs.existsSync(directory)) return output
  for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === 'dist' || entry.name.startsWith('.')) continue
    const full = path.join(directory, entry.name)
    if (entry.isDirectory()) output.push(...walk(full, extensions))
    else if (extensions.includes(path.extname(entry.name))) output.push(full)
  }
  return output
}

const frontendFiles = walk(path.join(root, 'frontend', 'src'), ['.js', '.vue'])
const backendFiles = walk(path.join(root, 'backend'), ['.go'])
const allKeys = new Set(Object.values(flat).flatMap(dict => Object.keys(dict)))
const referenced = new Set()

// 前端：只检查 t('key') / $t('key') 里的字面量 key，避免把 article.is_starred 这类代码属性误判成文案。
const frontendPattern = new RegExp(`\\$?t\\(\\s*['"]([\\w.-]+)['"]`, 'g')
for (const file of frontendFiles) {
  const content = fs.readFileSync(file, 'utf8')
  for (const match of content.matchAll(frontendPattern)) {
    const key = match[1]
    if (!key.match(new RegExp(`^(?:${NAMESPACES})\\.`))) continue
    referenced.add(key)
    if (!allKeys.has(key) && !allKeys.has(`${key}.other`)) {
      errors.push(`${path.relative(root, file)} 引用了不存在的文案 key "${key}"`)
    }
  }
}

// 后端：API message_key 与设置建议依据 key 都在 api.* / settings.reason.* 命名空间下。
const backendPattern = /"(api\.[A-Za-z0-9_.-]+|settings\.reason\.[A-Za-z0-9_.-]+)"/g
for (const file of backendFiles) {
  const content = fs.readFileSync(file, 'utf8')
  for (const match of content.matchAll(backendPattern)) {
    const key = match[1]
    referenced.add(key)
    if (!allKeys.has(key) && !allKeys.has(`${key}.other`)) {
      errors.push(`${path.relative(root, file)} 引用了不存在的文案 key "${key}"`)
    }
  }
}

// 未被任何源码引用的 key（字典自身不算引用）。保留按前缀动态拼 key 的例外。
const usageText = [
  ...frontendFiles.filter(file => !file.includes(path.join('i18n', 'locales'))),
  ...backendFiles,
].map(file => fs.readFileSync(file, 'utf8')).join('\n')
for (const key of allKeys) {
  const base = key.replace(/\.(zero|one|two|few|many|other)$/, '')
  if (base.startsWith('settings.retentionPreset.') && usageText.includes('settings.retentionPreset.')) continue
  if (!usageText.includes(base)) errors.push(`文案 key "${base}" 没有被任何源码引用`)
}

if (errors.length) {
  console.error('i18n 校验失败：')
  for (const error of [...new Set(errors)]) console.error(' - ' + error)
  process.exit(1)
}

const total = Object.values(flat).reduce((sum, dict) => sum + Object.keys(dict).length, 0)
console.log(`i18n 校验通过：${Object.keys(groups).length} 个逻辑 key，${total} 条文案，源码引用 ${referenced.size} 个 key`)
