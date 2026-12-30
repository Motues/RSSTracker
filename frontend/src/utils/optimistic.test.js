import { describe, expect, it, vi } from 'vitest'
import { runOptimistic } from './optimistic'

describe('runOptimistic', () => {
  it('keeps the applied state on success and balances pending counter', async () => {
    const state = { value: 'old' }
    const pending = vi.fn()
    const onError = vi.fn()
    const ok = await runOptimistic({
      apply: () => {
        const snapshot = state.value
        state.value = 'new'
        return snapshot
      },
      rollback: snapshot => { state.value = snapshot },
      commit: async () => {},
      onError,
      onPending: pending,
    })
    expect(ok).toBe(true)
    expect(state.value).toBe('new')
    expect(onError).not.toHaveBeenCalled()
    expect(pending.mock.calls).toEqual([[1], [-1]])
  })

  it('rolls back and reports the error when commit fails', async () => {
    const state = { value: 'old' }
    const pending = vi.fn()
    const onError = vi.fn()
    const error = new Error('network')
    const ok = await runOptimistic({
      apply: () => {
        const snapshot = state.value
        state.value = 'new'
        return snapshot
      },
      rollback: snapshot => { state.value = snapshot },
      commit: async () => { throw error },
      onError,
      onPending: pending,
    })
    expect(ok).toBe(false)
    expect(state.value).toBe('old')
    expect(onError).toHaveBeenCalledWith(error)
    expect(pending.mock.calls).toEqual([[1], [-1]])
  })
})
