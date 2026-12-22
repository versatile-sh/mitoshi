import { describe, expect, it } from 'vite-plus/test'
import type { Failure } from '../diagnosis/types'
import { causeShares, groupCauses } from './derive'

const failure = (over: Partial<Failure>): Failure => ({
  id: 'f',
  job_id: 1,
  kind: 'test',
  title: 'TestX fails',
  message: 'm',
  excerpt: null,
  hint: 'fix it',
  ...over,
})

const run = (id: number) => ({ repo: 'o/a', id, attempt: 1 })

describe('groupCauses', () => {
  it('merges the same cause across runs and ranks by affected runs', () => {
    const out = groupCauses([
      { run: run(1), failures: [failure({}), failure({ kind: 'lint', title: 'unused import' })] },
      { run: run(2), failures: [failure({ count: 3, flaky: true })] },
      { run: run(3), failures: [failure({ kind: 'lint', title: 'unused import' })] },
    ])
    expect(out.map((c) => [c.kind, c.runs.length, c.occurrences])).toEqual([
      ['test', 2, 4],
      ['lint', 2, 2],
    ])
    expect(out[0]?.flaky).toBe(true)
    expect(out[1]?.flaky).toBe(false)
  })

  it('counts a run once per cause and drops gate failures', () => {
    const out = groupCauses([
      {
        run: run(1),
        failures: [failure({}), failure({ id: 'g' }), failure({ kind: 'gate', title: 'needs' })],
      },
    ])
    expect(out).toHaveLength(1)
    expect(out[0]?.runs).toHaveLength(1)
    expect(out[0]?.occurrences).toBe(2)
  })

  it('is empty without failures', () => {
    expect(groupCauses([])).toEqual([])
  })
})

describe('causeShares', () => {
  it('adds the occurrences of each kind and keeps flaky causes apart', () => {
    const causes = groupCauses([
      {
        run: run(1),
        failures: [
          failure({}),
          failure({ kind: 'lint', title: 'a' }),
          failure({ kind: 'lint', title: 'b', count: 2 }),
        ],
      },
      { run: run(2), failures: [failure({ title: 'other', flaky: true })] },
    ])
    const shares = causeShares(causes)
    expect(shares.find((s) => s.key === 'lint')?.value).toBe(3)
    expect(shares.find((s) => s.key === 'test')?.value).toBe(1)
    expect(shares.find((s) => s.key === 'flaky')).toMatchObject({ label: 'Flaky', value: 1, tone: 'warn' })
  })
})
