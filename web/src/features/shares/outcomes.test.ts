import { describe, expect, it } from 'vite-plus/test'
import { runOf } from './fixture'
import { outcomeOf, outcomeShares } from './outcomes'

const run = runOf

describe('outcomeOf', () => {
  it('counts an unfinished run as running whatever its conclusion', () => {
    expect(outcomeOf(run({ status: 'in_progress' }))).toBe('running')
  })

  it('counts failure and timeout as failed', () => {
    expect(outcomeOf(run({ conclusion: 'failure' }))).toBe('failed')
    expect(outcomeOf(run({ conclusion: 'timed_out' }))).toBe('failed')
  })

  it('keeps cancelled, skipped and success apart', () => {
    expect(outcomeOf(run({ conclusion: 'cancelled' }))).toBe('cancelled')
    expect(outcomeOf(run({ conclusion: 'skipped' }))).toBe('skipped')
    expect(outcomeOf(run({}))).toBe('passed')
  })
})

describe('outcomeShares', () => {
  it('counts every run once and links only the outcomes the list can filter on', () => {
    const out = outcomeShares([run({}), run({}), run({ conclusion: 'failure' }), run({ conclusion: 'cancelled' })])
    expect(out.reduce((s, o) => s + o.value, 0)).toBe(4)
    expect(out.find((o) => o.key === 'passed')).toMatchObject({ value: 2, filter: 'success' })
    expect(out.find((o) => o.key === 'failed')).toMatchObject({ value: 1, filter: 'failed' })
    expect(out.find((o) => o.key === 'cancelled')?.filter).toBeNull()
  })
})
