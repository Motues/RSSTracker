import { describe, expect, it } from 'vitest'
import {
  MAX_CURSOR_LENGTH,
  MAX_PAGE_CURSORS,
  MAX_PREF_PAGE,
  PAGE_SIZE_OPTIONS,
  isCursorChainValid,
  sanitizePrefs,
} from './prefs'

describe('sanitizePrefs', () => {
  it('falls back to defaults for invalid types and enums', () => {
    const prefs = sanitizePrefs({
      viewMode: 'grid',
      sortOrder: 'random',
      timeRange: '1y',
      filterStatus: 'seen',
      starredOnly: 'yes',
      grouped: 1,
      pageSize: 15,
      page: '2',
      pageCursors: 'oops',
      selectedFeedId: '5',
      selectedFolderId: 7,
      keyword: 'x'.repeat(300),
    })
    expect(prefs.viewMode).toBe('card')
    expect(prefs.sortOrder).toBe('desc')
    expect(prefs.timeRange).toBe('all')
    expect(prefs.filterStatus).toBe('unread')
    expect(prefs.starredOnly).toBe(false)
    expect(prefs.grouped).toBe(false)
    expect(prefs.pageSize).toBe(10)
    expect(prefs.page).toBe(1)
    expect(prefs.pageCursors).toEqual([])
    expect(prefs.selectedFeedId).toBe(null)
    expect(prefs.selectedFolderId).toBe(7)
    expect(prefs.keyword.length).toBe(200)
  })

  it('accepts valid values', () => {
    const prefs = sanitizePrefs({
      viewMode: 'compact',
      sortOrder: 'asc',
      timeRange: '7d',
      filterStatus: 'read',
      starredOnly: true,
      grouped: true,
      pageSize: 20,
      page: 2,
      pageCursors: ['', 'cursor-1', 'cursor-2'],
      selectedFeedId: 3,
      selectedFolderId: null,
      keyword: 'vue',
    })
    expect(prefs.viewMode).toBe('compact')
    expect(prefs.pageSize).toBe(20)
    expect(prefs.page).toBe(2)
    expect(prefs.pageCursors).toEqual(['', 'cursor-1', 'cursor-2'])
    expect(prefs.selectedFeedId).toBe(3)
  })

  it('validates page range and cursor chain', () => {
    expect(sanitizePrefs({ page: 3, pageCursors: ['', 'c1', 'c2'] }).page).toBe(3)
    expect(sanitizePrefs({ page: 3, pageCursors: ['', 'c1', ''] })).toMatchObject({ page: 1, pageCursors: [] })
    expect(sanitizePrefs({ page: 3, pageCursors: ['', 'c1'] })).toMatchObject({ page: 1, pageCursors: [] })
    expect(sanitizePrefs({ page: 0, pageCursors: ['', 'c1'] })).toMatchObject({ page: 1, pageCursors: [] })
    expect(sanitizePrefs({ page: 1.5 })).toMatchObject({ page: 1, pageCursors: [] })
    expect(sanitizePrefs({ page: -1 })).toMatchObject({ page: 1, pageCursors: [] })
    expect(sanitizePrefs({ page: MAX_PREF_PAGE + 1 })).toMatchObject({ page: 1, pageCursors: [] })
    expect(sanitizePrefs({}).page).toBe(1)
  })

  it('bounds the cursor array and keeps only strings', () => {
    expect(PAGE_SIZE_OPTIONS).toContain(50)
    const many = Array.from({ length: MAX_PAGE_CURSORS + 10 }, () => 'c')
    const prefs = sanitizePrefs({ pageCursors: many })
    expect(prefs.pageCursors.length).toBe(MAX_PAGE_CURSORS)

    const mixed = sanitizePrefs({ pageCursors: ['a', 42, null, 'b'] })
    expect(mixed.pageCursors).toEqual(['a', '', '', 'b'])

    const long = sanitizePrefs({ pageCursors: ['x'.repeat(MAX_CURSOR_LENGTH + 1)] })
    expect(long.pageCursors).toEqual([''])
  })

  it('checks cursor chains directly', () => {
    expect(isCursorChainValid(1, [])).toBe(true)
    expect(isCursorChainValid(2, ['', 'c'])).toBe(true)
    expect(isCursorChainValid(2, [''])).toBe(false)
    expect(isCursorChainValid(3, ['', 'c'])).toBe(false)
    expect(isCursorChainValid(0, [])).toBe(false)
  })
})
