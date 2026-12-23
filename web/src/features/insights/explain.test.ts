import { describe, expect, it } from 'vite-plus/test'
import type { Finding, Metric } from '../../model/types'
import { costOf, fixOf, happenedOf, matterOf, titleOf } from './explain'

const finding = (
  detector: string,
  kind: string,
  evidence: Record<string, number>,
  over: Partial<Finding> = {},
): Finding => ({
  id: `${detector}-x`,
  detector,
  target: 'portability (windows-latest)',
  title: `title of ${detector}`,
  severity: 'high',
  confidence: 'high',
  provisional: false,
  vs: '',
  evidence: Object.fromEntries(
    Object.entries(evidence).map(([k, v]): [string, Metric] => [
      k,
      { v, u: k.endsWith('_s') ? 's' : k === 'ratio' || k === 'share' ? 'ratio' : 'count' },
    ]),
  ),
  savings: { seconds: null, usd: null },
  action: { kind, text: 'do it' },
  ...over,
})

const shards = finding('PAR001', 'rebalance_shards', {
  max_s: 822,
  mean_s: 304.75,
  ratio: 2.7,
  jobs: 4,
})

describe('happenedOf', () => {
  it('states what the detector saw from its own numbers', () => {
    expect(happenedOf(shards)).toBe(
      'The slowest of 4 jobs in this matrix ran 13m 42s against a mean of 5m 05s, 2.70× the mean.',
    )
    expect(
      happenedOf(finding('PAR006', 'add_runner_capacity', { jobs: 10, total_s: 3307, worst_s: 628 })),
    ).toBe('10 jobs waited for a runner: 55m 07s in total, the longest 10m 28s.')
    expect(happenedOf(finding('QUE001', 'add_runner_capacity', { jobs: 12, p50_s: 20, p95_s: 400 }))).toBe(
      '12 jobs on one runner label waited for a runner: the p95 wait was 6m 40s, the median 20s.',
    )
    expect(happenedOf(finding('REL003', 'raise_or_cut_timeout', { duration_s: 1829, timeout_s: 1800 }))).toBe(
      'The job ran 30m 29s against a timeout of 30m 00s, 102% of the limit.',
    )
  })

  it('says both times of a slowdown, how much longer it took and what usual is', () => {
    const slow = (now: number, usual: number) =>
      happenedOf(
        finding('REG001', 'investigate_regression', { current_s: now, median_s: usual, history_runs: 20 }),
      )
    expect(slow(47, 2)).toBe(
      'It took 47s, usually 2s: 24 times as long as usual. Usual is the median of 20 earlier runs.',
    )
    expect(slow(190, 145)).toBe(
      'It took 3m 10s, usually 2m 25s: 31% longer than usual. Usual is the median of 20 earlier runs.',
    )
  })

  it('never claims a chain longer than the run it is part of', () => {
    expect(
      happenedOf(finding('PAR002', 'shorten_critical_path', { jobs: 7, path_s: 2400, wall_s: 1478 })),
    ).toBe(
      '7 jobs ran one after another up to the end of the 24m 38s run. Only these jobs decide when the run ends.',
    )
    expect(
      happenedOf(finding('PAR002', 'shorten_critical_path', { jobs: 3, path_s: 600, wall_s: 900 })),
    ).toBe(
      '3 jobs ran one after another up to the end of the 15m 00s run, 10m 00s of work in all. Only these jobs decide when the run ends.',
    )
  })

  it('names out-of-memory kills and counts one as one', () => {
    expect(happenedOf(finding('RES003', 'reduce_memory', { oom_kills: 1 }))).toContain('1 time')
  })

  it('falls back to the title when a number is missing', () => {
    expect(happenedOf(finding('PAR001', 'rebalance_shards', {}))).toBe('title of PAR001')
    expect(happenedOf(finding('FAIL001', 'fix_failure', {}))).toBe('title of FAIL001')
  })
})

const said = (title: string): string => titleOf({ occurrence: null, title })

describe('titleOf', () => {
  it('counts one as one and tells time as the rest of the page does', () => {
    expect(said('1 jobs waited for a runner: 334 s in total')).toBe(
      '1 job waited for a runner: 5m 34s in total',
    )
    expect(said('11 jobs waited for a runner: 45 s in total')).toBe(
      '11 jobs waited for a runner: 45s in total',
    )
  })

  it('says how often the same step ran', () => {
    expect(said('12x the same install step: 1177 s of runner time')).toBe(
      'The same install step 12 times, 19m 37s in all',
    )
  })

  it('never says a word twice', () => {
    expect(said('shards shards are unbalanced')).toBe('Shards are unbalanced')
  })
})

describe('matterOf', () => {
  it('has a reason for each built-in detector and none for others', () => {
    for (const id of ['PAR001', 'PAR005', 'RES003', 'REL003', 'REG001']) {
      expect(matterOf(finding(id, 'x', {})).length).toBeGreaterThan(20)
    }
    expect(matterOf(finding('FAIL001', 'fix_failure', {}))).toBe('')
  })

  it('tells a step the run waits for from one it does not wait for', () => {
    expect(matterOf(finding('PAR004', 'split_step', { path_jobs: 1 }))).toBe(
      'A job cannot finish faster than its longest step.',
    )
    expect(matterOf(finding('PAR004', 'split_step', {}))).toBe(
      'A job cannot finish faster than its longest step.',
    )
    expect(matterOf(finding('PAR004', 'speed_up_step', { path_jobs: 0 }))).toBe(
      'Every runner minute is billed, also in a job that the run does not wait for.',
    )
  })
})

describe('costOf', () => {
  it('says nothing when the detector gives no estimate', () => {
    expect(costOf(shards)).toBeNull()
  })

  it('joins the time and the money with the estimate method', () => {
    const f = finding(
      'PAR001',
      'rebalance_shards',
      {},
      { savings: { seconds: 518, usd: 0.4, method: 'to the mean' } },
    )
    expect(costOf(f)).toEqual({ text: '8m 38s of time and $0.40', method: 'to the mean' })
  })

  it('names runner time for duplicate work', () => {
    const f = finding('PAR005', 'share_step_result', {}, { savings: { seconds: 600, usd: null } })
    expect(costOf(f)?.text).toBe('10m 00s of runner time')
  })
})

describe('fixOf', () => {
  it('shards by the number of jobs the finding saw', () => {
    const fix = fixOf(shards)
    expect(fix?.lang).toBe('yaml')
    expect(fix?.code).toContain('shard: [1, 2, 3, 4]')
    expect(fix?.code).toContain(`--shard=\${{ matrix.shard }}/4`)
  })

  it('suggests a timeout about a quarter above the run seen', () => {
    const fix = fixOf(finding('REL003', 'raise_or_cut_timeout', { duration_s: 1829, timeout_s: 1800 }))
    expect(fix?.code).toContain('timeout-minutes: 40')
  })

  it('quotes names that come from the workflow', () => {
    const fix = fixOf(
      finding('PAR005', 'share_step_result', {}, { untrusted: { step: 'Build "x"\nrun: evil' } }),
    )
    expect(fix?.code).toContain('name: "Build \\"x\\"\\nrun: evil"')
    expect(fix?.code).not.toContain('\nrun: evil')
  })

  it('quotes the workflow for the shell', () => {
    const fix = fixOf(finding('REG001', 'investigate_regression', {}), {
      repo: 'o/r',
      workflow: "it's ci",
    })
    expect(fix?.lang).toBe('bash')
    expect(fix?.code).toContain(`--repo o/r --workflow 'it'\\''s ci'`)
  })

  it('has no generic snippet for failures or custom rules', () => {
    expect(fixOf(finding('FAIL001', 'fix_failure', {}))).toBeNull()
    expect(fixOf(finding('ORG001', 'custom_rule', {}))).toBeNull()
  })

  it('does not offer more machines for a job the run does not wait for', () => {
    const fix = fixOf(
      finding('PAR004', 'speed_up_step', { path_jobs: 0 }, { untrusted: { step: 'Run the unit tests' } }),
    )
    expect(fix?.code).toContain('name: "Run the unit tests"')
    expect(fix?.code).not.toContain('matrix')
  })

  it('covers every action kind a built-in detector emits', () => {
    const kinds = [
      'rebalance_shards',
      'shorten_critical_path',
      'split_step',
      'speed_up_step',
      'share_step_result',
      'add_runner_capacity',
      'reduce_setup',
      'review_cache',
      'use_smaller_runner_or_parallelize',
      'add_cpu_or_shard',
      'reduce_memory',
      'reduce_disk_io',
      'raise_or_cut_timeout',
      'investigate_regression',
      'review_cost',
    ]
    for (const kind of kinds) expect(fixOf(finding('X', kind, {}))?.code.length, kind).toBeGreaterThan(10)
  })
})
