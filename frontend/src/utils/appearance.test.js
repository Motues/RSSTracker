import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ACCENT_OPTIONS,
  DEFAULT_ACCENT,
  DEFAULT_DENSITY,
  DENSITY_OPTIONS,
  sanitizeAccent,
  sanitizeDensity,
} from './appearance'

describe('appearance options', () => {
  it('exposes the supported accents and densities', () => {
    expect(ACCENT_OPTIONS).toEqual(['orange', 'blue', 'green', 'purple', 'rose', 'teal'])
    expect(DENSITY_OPTIONS).toEqual(['comfortable', 'compact'])
  })
})

describe('sanitizeAccent', () => {
  it('keeps every supported accent', () => {
    ACCENT_OPTIONS.forEach(accent => expect(sanitizeAccent(accent)).toBe(accent))
  })

  it('falls back to orange for invalid values', () => {
    for (const value of [null, undefined, '', 'red', 'BLUE', 42, {}, []]) {
      expect(sanitizeAccent(value)).toBe(DEFAULT_ACCENT)
    }
    expect(DEFAULT_ACCENT).toBe('orange')
  })
})

describe('sanitizeDensity', () => {
  it('keeps every supported density', () => {
    DENSITY_OPTIONS.forEach(density => expect(sanitizeDensity(density)).toBe(density))
  })

  it('falls back to comfortable for invalid values', () => {
    for (const value of [null, undefined, '', 'dense', 'COMPACT', 1, {}, []]) {
      expect(sanitizeDensity(value)).toBe(DEFAULT_DENSITY)
    }
    expect(DEFAULT_DENSITY).toBe('comfortable')
  })
})

describe('useAppearance', () => {
  // 当前 Node 版本自带未启用的全局 localStorage，会遮蔽 jsdom 的实现，这里用内存实现替换。
  const createStorage = () => {
    const map = new Map()
    return {
      getItem: key => (map.has(key) ? map.get(key) : null),
      setItem: (key, value) => map.set(String(key), String(value)),
      removeItem: key => map.delete(key),
      clear: () => map.clear(),
    }
  }

  let storage

  beforeEach(() => {
    storage = createStorage()
    vi.stubGlobal('localStorage', storage)
    document.documentElement.removeAttribute('data-accent')
    document.documentElement.removeAttribute('data-density')
    vi.resetModules()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('loads sanitized preferences from localStorage and applies them', async () => {
    storage.setItem('rss_accent', 'blue')
    storage.setItem('rss_density', 'compact')
    const { useAppearance } = await import('../composables/useAppearance')
    const { accent, density } = useAppearance()
    expect(accent.value).toBe('blue')
    expect(density.value).toBe('compact')
    expect(document.documentElement.getAttribute('data-accent')).toBe('blue')
    expect(document.documentElement.getAttribute('data-density')).toBe('compact')
  })

  it('falls back for invalid stored values', async () => {
    storage.setItem('rss_accent', 'neon')
    storage.setItem('rss_density', 'tiny')
    const { useAppearance } = await import('../composables/useAppearance')
    const { accent, density } = useAppearance()
    expect(accent.value).toBe('orange')
    expect(density.value).toBe('comfortable')
    expect(document.documentElement.getAttribute('data-accent')).toBe('orange')
    expect(document.documentElement.getAttribute('data-density')).toBe('comfortable')
  })

  it('persists and applies values through setters', async () => {
    const { useAppearance } = await import('../composables/useAppearance')
    const { accent, density, setAccent, setDensity } = useAppearance()

    setAccent('teal')
    setDensity('compact')
    expect(accent.value).toBe('teal')
    expect(storage.getItem('rss_accent')).toBe('teal')
    expect(document.documentElement.getAttribute('data-accent')).toBe('teal')
    expect(density.value).toBe('compact')
    expect(storage.getItem('rss_density')).toBe('compact')
    expect(document.documentElement.getAttribute('data-density')).toBe('compact')

    setAccent('bogus')
    setDensity('bogus')
    expect(accent.value).toBe('orange')
    expect(storage.getItem('rss_accent')).toBe('orange')
    expect(document.documentElement.getAttribute('data-accent')).toBe('orange')
    expect(density.value).toBe('comfortable')
    expect(storage.getItem('rss_density')).toBe('comfortable')
    expect(document.documentElement.getAttribute('data-density')).toBe('comfortable')
  })
})
