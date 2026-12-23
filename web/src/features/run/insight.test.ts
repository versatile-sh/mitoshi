import { describe, expect, it } from 'vite-plus/test'
import {
  approx,
  byImpact,
  compareOf,
  detailsOf,
  findingTitle,
  gapsOf,
  isNews,
  labelOf,
  leadOf,
  placeOf,
  plainTitle,
  savingOf,
  savingShort,
} from './insight'
import { duration } from '../../lib/format'
import { finding } from './testViews'

const slower = (now: number, usual: number, untrusted: Record<string, string>) =>
  finding({
    detector: 'REG001',
    title: `Took ${duration(now)}, usually ${duration(usual)}`,
    untrusted,
    evidence: {
      current_s: { v: now, u: 's' },
      median_s: { v: usual, u: 's' },
      delta_s: { v: now - usual, u: 's' },
      delta_pct: { v: (100 * (now - usual)) / usual, u: 'pct' },
      history_runs: { v: 20, u: 'count' },
    },
  })

const change = (now: number, usual: number) =>
  detailsOf(slower(now, usual, { job: 'build' })).find((d) => d.key === 'delta_pct')?.value

describe('plainTitle', () => {
  it('names what took longer than usual, and the job of a step', () => {
    expect(plainTitle(slower(190, 145, { job: 'Browser tests' }))).toBe(
      'Browser tests took 3m 10s, usually 2m 25s',
    )
    expect(plainTitle(slower(47, 2, { job: 'build', step: 'Run ./.github/actions/tools' }))).toBe(
      'Run ./.github/actions/tools took 47s, usually 2s (job build)',
    )
  })
  it('keeps the title of other detectors', () => {
    expect(plainTitle(finding({}))).toBe('One of 3 jobs runs 2.2 times as long as the others')
  })
})

describe('findingTitle', () => {
  it('leaves the place out', () => {
    expect(findingTitle(slower(47, 2, { job: 'build', step: 'Install the tools' }))).toBe(
      'Install the tools took 47s, usually 2s',
    )
    const going = { ...slower(47, 2, { job: 'build' }), title: 'Takes 47s so far, usually 2s' }
    expect(findingTitle(going)).toBe('build takes 47s so far, usually 2s')
  })
  it('keeps the title of an analysis that was stored before it had these words', () => {
    const old = { ...slower(47, 2, { job: 'build' }), title: '2233% slower than the history median' }
    expect(findingTitle(old)).toBe('2233% slower than the history median')
  })
})

describe('placeOf', () => {
  it('names the job and the step without the pinned commit', () => {
    const f = finding({
      target: 'check/4',
      untrusted: { job: 'check', step: 'Run actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5' },
    })
    expect(placeOf(f)).toBe('check · actions/setup-go')
  })
  it('names every job of a repeated step, and the file and line of a failure', () => {
    expect(placeOf(finding({ untrusted: { job: 'a (1)', jobs: 'a (1), a (2)', step: 'Test' } }))).toBe(
      'a (1), a (2) · Test',
    )
    expect(
      placeOf(
        finding({ evidence: { line: { v: 6, u: 'count' } }, untrusted: { job: 'go', file: 'a_test.go' } }),
      ),
    ).toBe('go · a_test.go:6')
  })
  it('puts the chain of jobs in words', () => {
    expect(placeOf(finding({ target: 'run', untrusted: { path: 'build > test > ci-ok' } }))).toBe(
      'build, then test, then ci-ok',
    )
  })
  it('says which job a finding of many jobs points at', () => {
    expect(placeOf(finding({ untrusted: { group: 'shards', slowest_job: 'shards (4)' } }))).toBe(
      'Slowest: shards (4)',
    )
    expect(placeOf(finding({ target: 'run', untrusted: { worst_job: 'e2e (2)' } }))).toBe(
      'Longest wait: e2e (2)',
    )
  })
  it('names the job of a step that took longer, as the title names the step', () => {
    expect(placeOf(slower(47, 2, { job: 'build', step: 'Install the tools' }))).toBe('build')
    expect(placeOf(slower(190, 145, { job: 'Browser tests' }))).toBe('Whole job')
  })
  it('falls back to the runners, the whole run or the target', () => {
    expect(placeOf(finding({ target: 'runner:linux' }))).toBe('linux runners')
    expect(placeOf(finding({ target: 'run' }))).toBe('Whole run')
    expect(placeOf(finding({}))).toBe('portability (macos-15-intel)')
  })
})

describe('isNews', () => {
  const title = '14 jobs waited for a runner: 1h 12m in total'
  it('is false when every figure was said already', () => {
    expect(isNews('1h 12m', title)).toBe(false)
    expect(isNews('The run billed 52 minutes, about $0.31.', 'Run billed 52 min, about $0.31')).toBe(false)
  })
  it('is true for a new figure, also one inside a known one', () => {
    expect(isNews('14 jobs waited: 1h 12m in total, the longest 8m 29s.', title)).toBe(true)
    expect(isNews('4', title)).toBe(true)
  })
  it('compares words when there is no figure', () => {
    expect(isNews('Diagnosed from the job log', title)).toBe(true)
    expect(isNews('Type string is wrong.', 'TS2322: Type string is wrong')).toBe(false)
  })
})

describe('leadOf', () => {
  const failed = finding({
    detector: 'FAIL001',
    title: 'TestSum failed',
    happened: 'A test failed, and with it its job.',
    untrusted: { message: 'got 3, want 2' },
  })
  it('is the message of a failure, and the sentence of the check once the title holds that', () => {
    expect(leadOf(failed, failed.title)).toBe('got 3, want 2')
    expect(leadOf(failed, 'TestSum failed: got 3, want 2')).toBe('A test failed, and with it its job.')
  })
  it('is the sentence of the check for everything else', () => {
    const happened = 'It ran 13m 42s, the others 5m 05s on average.'
    expect(leadOf(finding({ happened }), 'One of 3 jobs runs 2.7 times as long')).toBe(happened)
  })
  it('is empty for an analysis that was stored without it, so that nothing is said twice', () => {
    expect(leadOf(finding({}), 'One of 3 jobs')).toBe('')
  })
})

describe('gapsOf', () => {
  it('gathers the checks that were skipped for the same reason', () => {
    const skipped = [
      { id: 'RES001', reason: 'nothing was measured on the machines' },
      { id: 'history', reason: 'they could not be read' },
      { id: 'X1', reason: 'nothing was measured on the machines' },
    ]
    expect(gapsOf(skipped, { RES001: 'Idle machine' })).toEqual([
      { reason: 'nothing was measured on the machines', checks: ['Idle machine', 'X1'] },
      { reason: 'they could not be read', checks: ['Earlier runs'] },
    ])
  })
})

describe('compareOf', () => {
  it('reads the demo keys of an uneven split and derives the even one from the saving', () => {
    const c = compareOf(
      finding({
        evidence: { max: { v: 1829, u: 's' }, ratio: { v: 2.16, u: 'ratio' } },
        savings: { seconds: 984, usd: null },
      }),
    )
    expect(c?.now.v).toBe(1829)
    expect(c?.ideal.v).toBe(845)
    expect(c?.verdict).toBe('2.2 times as long as the average part; up to 25% longer counts as even')
  })
  it('reads the backend keys of an uneven split', () => {
    const c = compareOf(
      finding({
        evidence: { max_s: { v: 822, u: 's' }, ideal_s: { v: 305, u: 's' }, mean_s: { v: 305, u: 's' } },
      }),
    )
    expect(c?.now.v).toBe(822)
    expect(c?.ideal.v).toBe(305)
    expect(c?.scale).toBe(822)
  })
  it('draws a resource against the level it stays healthy up to', () => {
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
    expect(rows.map((r) => r.label)).toEqual(['Even split', 'Spread between the parts', 'Jobs affected'])
    expect(rows.map((r) => r.value)).toEqual(['12m 01s', '83%', '3'])
  })
  it('names what the machine did in words a person knows', () => {
    const pct = { v: 96, u: 'pct' }
    const labels = ['cpu_p95', 'mem_peak_pct', 'iowait_avg', 'psi_cpu_max', 'psi_io_max'].map(labelOf)
    expect(labels).toEqual([
      'CPU at its busiest',
      'Memory at its fullest',
      'Disk wait, average',
      'Work that waited for the CPU, at most',
      'Work that waited for the disk, at most',
    ])
    const c = compareOf(finding({ detector: 'RES002', evidence: { cpu_p95: pct } }))
    expect([c?.now.label, c?.ideal.label]).toEqual(['CPU at its busiest', 'Healthy up to'])
  })
  it('says how many times as long from about double on, and a share below that', () => {
    expect(change(190, 145)).toBe('31%')
    expect(change(120, 60)).toBe('twice as long')
    expect(change(144, 60)).toBe('2.4 times as long')
    expect(change(47, 2)).toBe('24 times as long')
  })
  it('humanizes an unknown key', () => {
    expect(labelOf('warm_up_s')).toBe('Warm up')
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
