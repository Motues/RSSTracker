import { afterEach, describe, expect, it, vi } from 'vitest'
import { isSafeExternalUrl, openExternal } from './format'

describe('isSafeExternalUrl', () => {
  it('accepts only http and https URLs', () => {
    expect(isSafeExternalUrl('https://example.com/post')).toBe(true)
    expect(isSafeExternalUrl('http://example.com')).toBe(true)
    expect(isSafeExternalUrl('  https://example.com/a?b=1  ')).toBe(true)
  })

  it('rejects dangerous or malformed URLs', () => {
    ;[
      'javascript:alert(1)',
      'JAVASCRIPT:alert(1)',
      'data:text/html,<script>alert(1)</script>',
      'vbscript:msgbox(1)',
      'file:///etc/passwd',
      'mailto:someone@example.com',
      '//example.com/path',
      '/relative/path',
      '',
      '   ',
      'https://',
      null,
      undefined,
      123,
    ].forEach(url => expect(isSafeExternalUrl(url)).toBe(false))
  })
})

describe('openExternal', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('does not navigate for unsafe protocols', () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    expect(openExternal('javascript:alert(1)')).toBe(false)
    expect(openExternal('')).toBe(false)
    expect(click).not.toHaveBeenCalled()
  })

  it('opens safe links in a new tab without leaking the referrer', () => {
    let captured = null
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function () {
      captured = { href: this.href, rel: this.rel, target: this.target }
    })
    expect(openExternal('https://example.com/post')).toBe(true)
    expect(click).toHaveBeenCalledTimes(1)
    expect(captured.target).toBe('_blank')
    expect(captured.rel).toContain('noreferrer')
    expect(captured.rel).toContain('noopener')
    expect(captured.href).toBe('https://example.com/post')
    expect(document.querySelector('a')).toBeNull()
  })
})
