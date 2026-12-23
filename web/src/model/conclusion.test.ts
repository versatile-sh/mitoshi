import { describe, expect, it } from 'vite-plus/test'
import { hasFailedConclusion, isFailedConclusion, isFailedItem, hasResult } from './conclusion'

describe('isFailedConclusion', () => {
  it('is true for failure and timed_out only', () => {
    expect(isFailedConclusion('failure')).toBe(true)
    expect(isFailedConclusion('timed_out')).toBe(true)
    for (const c of ['success', 'cancelled', 'skipped', 'neutral', '', null, undefined])
      expect(isFailedConclusion(c)).toBe(false)
  })
})

describe('isFailedItem', () => {
  it('needs a finished status', () => {
    expect(isFailedItem({ status: 'completed', conclusion: 'failure' })).toBe(true)
    expect(isFailedItem({ status: 'in_progress', conclusion: 'failure' })).toBe(false)
    expect(isFailedItem({ status: 'completed', conclusion: 'success' })).toBe(false)
  })
})

const settled = (conclusion: string) => hasResult({ status: 'completed', conclusion })

describe('hasResult', () => {
  it('is true for what passed or failed, never for what was cancelled or skipped', () => {
    expect(['success', 'failure', 'timed_out'].every(settled)).toBe(true)
    expect(['cancelled', 'skipped', 'neutral', ''].some(settled)).toBe(false)
    expect(hasResult({ status: 'in_progress', conclusion: '' })).toBe(false)
  })
})

describe('hasFailedConclusion', () => {
  it('reads the conclusion alone', () => {
    expect(hasFailedConclusion({ conclusion: 'timed_out' })).toBe(true)
    expect(hasFailedConclusion({})).toBe(false)
  })
})
