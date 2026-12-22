import { describe, expect, it } from 'vite-plus/test'
import { approx, byImpact, compareOf, detailsOf, labelOf, plainTitle, savingOf, savingShort } from './insight'
import { finding } from './testViews'

describe('plainTitle', () => {
  it('names the platform of an unbalanced shard set', () => {
    expect(plainTitle(finding({}))).toBe('macOS shards are unbalanced')
    expect(plainTitle(finding({ target: 'portability (windows-latest)' }))).toBe(
      'Windows shards are unbalanced',
    )
    expect(plainTitle(finding({ target: 'race' }))).toBe('race shards are unbalanced')
  })
  it('names the job and the step that got slower', () => {
    const slow = finding({ detector: 'REG001', title: '22% slower than the history median' })
    expect(plainTitle({ ...slow, untrusted: { job: 'browser (3/4)' } })).toBe(
      '22% slower than the history median: browser (3/4)',
    )
    expect(plainTitle({ ...slow, untrusted: { job: 'check', step: 'go vet' } })).toBe(
      '22% slower than the history median: check, step go vet',
    )
    expect(plainTitle(slow)).toBe('22% slower than the history median')
  })
  it('keeps the title of other detectors', () => {
    expect(plainTitle(finding({ detector: 'PAR006', title: 'Jobs waited 57.5 min in queue' }))).toBe(
      'Jobs waited 57.5 min in queue',
    )
  })
})

describe('compareOf', () => {
  it('reads the demo keys of a shard imbalance and derives the ideal from the saving', () => {
    const c = compareOf(
      finding({
        evidence: { max: { v: 1829, u: 's' }, ratio: { v: 2.16, u: 'ratio' } },
        savings: { seconds: 984, usd: null },
      }),
    )
    expect(c?.now.v).toBe(1829)
    expect(c?.ideal.v).toBe(845)
    expect(c?.verdict).toContain('2.16×')
  })
  it('reads the backend keys of a shard imbalance', () => {
    const c = compareOf(
      finding({
        evidence: { max_s: { v: 822, u: 's' }, ideal_s: { v: 305, u: 's' }, mean_s: { v: 305, u: 's' } },
      }),
    )
    expect(c?.now.v).toBe(822)
    expect(c?.ideal.v).toBe(305)
    expect(c?.scale).toBe(822)
  })
  it('draws a resource against its saturation line', () => {
    const c = compareOf(finding({ detector: 'RES002', evidence: { cpu_p95: { v: 96, u: 'pct' } } }))
    expect(c?.ideal.v).toBe(90)
    expect(c?.scale).toBe(100)
  })
  it('draws nothing when the evidence is missing', () => {
    expect(compareOf(finding({ evidence: {} }))).toBeNull()
    expect(compareOf(finding({ detector: 'PAR006', evidence: { total_s: { v: 3, u: 's' } } }))).toBeNull()
  })
})

describe('savingOf', () => {
  it('states the saving per run, with the cost when known', () => {
    expect(savingOf(finding({ savings: { seconds: 720, usd: null } }))).toBe('saves ~12 min per run')
    expect(savingOf(finding({ savings: { seconds: 984, usd: 0.79 } }))).toBe('saves ~16 min per run ($0.79)')
    expect(savingOf(finding({}))).toBeNull()
  })
  it('keeps the short form to one phrase and prefers the time', () => {
    expect(savingShort(finding({ savings: { seconds: 720, usd: 0.79 } }))).toBe('saves ~12 min')
    expect(savingShort(finding({ savings: { seconds: null, usd: 0.79 } }))).toBe('saves ~$0.79')
    expect(savingShort(finding({}))).toBeNull()
  })
  it('rounds to a readable unit', () => {
    expect(approx(40)).toBe('40 s')
    expect(approx(517)).toBe('9 min')
    expect(approx(7200)).toBe('2.0 h')
  })
})

describe('details', () => {
  it('translates every evidence key to a plain label with its unit', () => {
    const rows = detailsOf(
      finding({
        evidence: { ideal_s: { v: 721, u: 's' }, cv: { v: 0.83, u: 'ratio' }, jobs: { v: 3, u: 'count' } },
      }),
    )
    expect(rows.map((r) => r.label)).toEqual(['Even split', 'Spread between shards', 'Jobs affected'])
    expect(rows.map((r) => r.value)).toEqual(['12m 01s', '83%', '3'])
  })
  it('humanizes an unknown key', () => {
    expect(labelOf('queue_wait_s')).toBe('Queue wait')
    expect(labelOf('billed_min_linux')).toBe('Billed minutes, linux')
  })
})

describe('byImpact', () => {
  it('sorts by severity, then by saving', () => {
    const a = finding({ id: 'a', severity: 'medium', savings: { seconds: 900, usd: null } })
    const b = finding({ id: 'b', severity: 'high', savings: { seconds: 10, usd: null } })
    const c = finding({ id: 'c', severity: 'medium', savings: { seconds: 20, usd: null } })
    expect([a, c, b].toSorted(byImpact).map((f) => f.id)).toEqual(['b', 'a', 'c'])
  })
})
