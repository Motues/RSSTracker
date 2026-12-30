import { describe, expect, it } from 'vitest'
import { validateSettingsForm } from './settingsValidation'

const limits = { min_concurrency: 1, max_concurrency: 32, max_retention_days: 3650 }
const validForm = {
  retention_days: 30,
  retention_scope: 'read',
  fetch_concurrency: 4,
  fetch_interval: ' 8h ',
}

describe('validateSettingsForm', () => {
  it('accepts valid values and normalizes the interval', () => {
    expect(validateSettingsForm(validForm, limits)).toEqual({
      ok: true,
      value: { retention_days: 30, retention_scope: 'read', fetch_concurrency: 4, fetch_interval: '8h' },
    })
    expect(validateSettingsForm({ ...validForm, retention_days: '0' }, limits).value.retention_days).toBe(0)
    expect(validateSettingsForm({ ...validForm, retention_scope: 'weird' }, limits).value.retention_scope).toBe('read')
  })

  it('rejects empty, NaN, fractional and out-of-range retention days', () => {
    expect(validateSettingsForm({ ...validForm, retention_days: '' }, limits))
      .toEqual({ ok: false, key: 'settings.validation.retentionRequired' })
    expect(validateSettingsForm({ ...validForm, retention_days: '   ' }, limits).key)
      .toBe('settings.validation.retentionRequired')
    expect(validateSettingsForm({ ...validForm, retention_days: 'abc' }, limits).key)
      .toBe('settings.validation.retentionInteger')
    expect(validateSettingsForm({ ...validForm, retention_days: Number.NaN }, limits).key)
      .toBe('settings.validation.retentionInteger')
    expect(validateSettingsForm({ ...validForm, retention_days: Infinity }, limits).key)
      .toBe('settings.validation.retentionInteger')
    expect(validateSettingsForm({ ...validForm, retention_days: 1.5 }, limits).key)
      .toBe('settings.validation.retentionInteger')
    expect(validateSettingsForm({ ...validForm, retention_days: -1 }, limits))
      .toEqual({ ok: false, key: 'settings.validation.retentionRange', params: { max: 3650 } })
    expect(validateSettingsForm({ ...validForm, retention_days: 3651 }, limits).key)
      .toBe('settings.validation.retentionRange')
  })

  it('rejects empty, NaN and out-of-range concurrency', () => {
    expect(validateSettingsForm({ ...validForm, fetch_concurrency: '' }, limits))
      .toEqual({ ok: false, key: 'settings.validation.concurrencyRequired' })
    expect(validateSettingsForm({ ...validForm, fetch_concurrency: 'many' }, limits).key)
      .toBe('settings.validation.concurrencyInteger')
    expect(validateSettingsForm({ ...validForm, fetch_concurrency: Number.NaN }, limits).key)
      .toBe('settings.validation.concurrencyInteger')
    expect(validateSettingsForm({ ...validForm, fetch_concurrency: 0 }, limits))
      .toEqual({ ok: false, key: 'settings.validation.concurrencyRange', params: { min: 1, max: 32 } })
    expect(validateSettingsForm({ ...validForm, fetch_concurrency: 33 }, limits).key)
      .toBe('settings.validation.concurrencyRange')
  })

  it('rejects a blank fetch interval', () => {
    expect(validateSettingsForm({ ...validForm, fetch_interval: '   ' }, limits))
      .toEqual({ ok: false, key: 'settings.validation.intervalRequired' })
  })
})
