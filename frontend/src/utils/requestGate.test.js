import { describe, expect, it } from 'vitest'
import { createRequestGate, isCanceledError } from './requestGate'

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms))

describe('createRequestGate', () => {
  it('aborts the previous request and only accepts the latest id', () => {
    const gate = createRequestGate()
    const first = gate.begin()
    let aborted = false
    first.signal.addEventListener('abort', () => { aborted = true })
    expect(gate.isLatest(first.id)).toBe(true)
    expect(first.signal.aborted).toBe(false)

    const second = gate.begin()
    expect(aborted).toBe(true)
    expect(first.signal.aborted).toBe(true)
    expect(gate.isLatest(first.id)).toBe(false)
    expect(gate.isLatest(second.id)).toBe(true)

    gate.cancel()
    expect(second.signal.aborted).toBe(true)
    expect(gate.isLatest(second.id)).toBe(false)
  })

  it('drops stale responses in a simulated race', async () => {
    const gate = createRequestGate()
    const applied = []
    const request = async (delay, value) => {
      const { id } = gate.begin()
      await sleep(delay)
      if (gate.isLatest(id)) applied.push(value)
    }
    await Promise.all([request(20, 'stale'), request(1, 'latest')])
    expect(applied).toEqual(['latest'])
  })
})

describe('isCanceledError', () => {
  it('recognizes axios/AbortController cancellations', () => {
    expect(isCanceledError({ code: 'ERR_CANCELED' })).toBe(true)
    expect(isCanceledError({ name: 'CanceledError' })).toBe(true)
    expect(isCanceledError({ name: 'AbortError' })).toBe(true)
    expect(isCanceledError({ __CANCEL__: true })).toBe(true)
    expect(isCanceledError(new Error('boom'))).toBe(false)
    expect(isCanceledError(null)).toBe(false)
  })
})
