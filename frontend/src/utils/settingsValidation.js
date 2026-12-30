// 设置表单边界校验（纯函数）：空值/NaN/非整数/越界都要明确报错，不能用 || 0 静默兜底。
const parseInteger = raw => {
  if (raw === '' || raw === null || raw === undefined) return { status: 'empty' }
  if (typeof raw !== 'number' && typeof raw !== 'string') return { status: 'invalid' }
  if (typeof raw === 'string' && raw.trim() === '') return { status: 'empty' }
  const value = typeof raw === 'number' ? raw : Number(raw.trim())
  if (!Number.isFinite(value) || !Number.isInteger(value)) return { status: 'invalid' }
  return { status: 'ok', value }
}

export function validateSettingsForm(form, limits) {
  const days = parseInteger(form.retention_days)
  if (days.status === 'empty') return { ok: false, key: 'settings.validation.retentionRequired' }
  if (days.status === 'invalid') return { ok: false, key: 'settings.validation.retentionInteger' }
  if (days.value < 0 || days.value > limits.max_retention_days) {
    return { ok: false, key: 'settings.validation.retentionRange', params: { max: limits.max_retention_days } }
  }

  const concurrency = parseInteger(form.fetch_concurrency)
  if (concurrency.status === 'empty') return { ok: false, key: 'settings.validation.concurrencyRequired' }
  if (concurrency.status === 'invalid') return { ok: false, key: 'settings.validation.concurrencyInteger' }
  if (concurrency.value < limits.min_concurrency || concurrency.value > limits.max_concurrency) {
    return {
      ok: false,
      key: 'settings.validation.concurrencyRange',
      params: { min: limits.min_concurrency, max: limits.max_concurrency },
    }
  }

  const interval = String(form.fetch_interval ?? '').trim()
  if (!interval) return { ok: false, key: 'settings.validation.intervalRequired' }

  return {
    ok: true,
    value: {
      retention_days: days.value,
      retention_scope: form.retention_scope === 'all' ? 'all' : 'read',
      fetch_concurrency: concurrency.value,
      fetch_interval: interval,
    },
  }
}
