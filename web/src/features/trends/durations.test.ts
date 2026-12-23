import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, RunSummary } from '../../model/types'
import { runAt } from '../repos/runAt.fixture'
import { durationLines, earlierLines, isMixed, nameOfLine, OWN_LINES, usualText } from './durations'

const HOUR = 3_600_000
const start = Date.parse('2026-12-20T00:00:00Z')
const buckets = [0, 1, 2].map((i) => ({ start: start + i * HOUR, end: start + (i + 1) * HOUR }))

const run = (
  workflow: string,
  hour: number,
  duration_s: number,
  conclusion: Conclusion = 'success',
): RunSummary => ({ ...runAt(new Date(start + hour * HOUR).toISOString()), workflow, duration_s, conclusion })

const times = (n: number, workflow: string): RunSummary[] =>
  Array.from({ length: n }, () => run(workflow, 0.5, 10 * n))

describe('durationLines', () => {
  it('is one line for each workflow, the slowest first, so that a short one does not pull a long one down', () => {
    const { own, rest } = durationLines(
      [run('lint', 0.1, 60), run('ci', 0.2, 1200), run('lint', 1.1, 80), run('ci', 2.5, 1300)],
      buckets,
    )
    expect(own).toEqual([
      { names: ['ci'], usual: 1200, values: [1200, null, 1300] },
      { names: ['lint'], usual: 60, values: [60, 80, null] },
    ])
    expect(rest).toBeNull()
  })

  it('leaves out runs that stopped early and those that were started again, which often repeat only some jobs', () => {
    const again = { ...run('ci', 0.3, 30), attempt: 2 }
    const { own } = durationLines([run('ci', 0.1, 600), run('ci', 0.2, 2, 'cancelled'), again], buckets)
    expect(own.map((l) => l.usual)).toEqual([600])
  })

  it('gives a line to the workflows that ran most and one to the others together', () => {
    const { own, rest } = durationLines(
      [times(1, 'f'), times(2, 'e'), times(6, 'a'), times(5, 'b'), times(4, 'c'), times(3, 'd')].flat(),
      buckets,
    )
    expect(own).toHaveLength(OWN_LINES)
    expect(own.flatMap((l) => l.names)).toEqual(['a', 'b', 'c'])
    expect(rest?.names).toEqual(['d', 'e', 'f'])
    expect(rest?.values).toEqual([20, null, null])
  })

  it('can tell the workflows of several repositories apart', () => {
    const runs = [run('ci', 0.1, 60), { ...run('ci', 0.2, 600), repo: 'o/other' }]
    expect(isMixed(runs)).toBe(false)
    expect(isMixed(runs, (r) => r.repo)).toBe(true)
    expect(durationLines(runs, buckets, (r) => r.repo).own).toHaveLength(2)
  })
})

describe('isMixed', () => {
  it('counts only the workflows of runs that passed or failed', () => {
    expect(isMixed([])).toBe(false)
    expect(isMixed([run('ci', 0, 60), run('lint', 0, 1, 'skipped')])).toBe(false)
    expect(isMixed([run('ci', 0, 60), run('lint', 0, 60)])).toBe(true)
  })
})

describe('earlierLines', () => {
  it('lays the period before over the present one', () => {
    const shiftMs = 3 * HOUR
    const past = buckets.map((b) => ({ start: b.start - shiftMs, end: b.end - shiftMs }))
    const previous = [run('ci', -2.5, 500), run('lint', -0.5, 50)]
    const [ci, none] = earlierLines(['ci', 'release'], { previous, buckets: past, shiftMs }, buckets)
    expect(ci?.values).toEqual([500, null, null])
    expect(none).toEqual({ names: ['release'], usual: null, values: [null, null, null] })
  })
})

describe('the name of a line', () => {
  it('is the workflow, and for several how many and which', () => {
    const line = { usual: 60, values: [] }
    expect(nameOfLine({ ...line, names: ['ci'] })).toEqual({ label: 'ci' })
    expect(nameOfLine({ ...line, names: ['a', 'b'] })).toEqual({ label: '2 others', tip: 'a, b' })
    const many = Array.from({ length: 10 }, (_, i) => `w${i}`)
    expect(nameOfLine({ ...line, names: many }).tip).toMatch(/w7 and 2 more workflows$/)
  })

  it('says the usual time of the range, and of the one before while they are compared', () => {
    const line = { names: ['ci'], usual: 60, values: [] }
    expect(usualText(line)).toBe('Usually 1m 00s in this range')
    expect(usualText(line, { ...line, usual: 90 })).toBe(
      'Usually 1m 00s in this range, 1m 30s in the previous period',
    )
    expect(usualText(line, { ...line, usual: null })).toContain('no run passed or failed')
  })
})
