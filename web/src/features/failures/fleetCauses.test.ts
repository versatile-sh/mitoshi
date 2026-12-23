import { describe, expect, it } from 'vite-plus/test'
import { DAY, HOUR } from '../../lib/chart/chartKit'
import type { RunSummary } from '../../model/types'
import {
  causesCsv,
  causesOf,
  failedRunsCsv,
  filterRows,
  isFailFiltered,
  mostOf,
  readFailFilter,
  rhythmOf,
  rowsOf,
  slotOf,
  stackOf,
  writeFailFilter,
  type FailFilter,
} from './fleetCauses'
import { readFailures } from './report'

const run = (id: number, over: Partial<RunSummary> = {}): RunSummary => ({
  provider: 'github',
  id,
  attempt: 1,
  repo: 'o/shop',
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  ref_class: 'default',
  status: 'completed',
  conclusion: 'failure',
  created_at: '2026-12-16T10:00:00Z',
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

const pr = { branch: 'feat/tax', event: 'pull_request', ref_class: 'pr' } as const

const runs = [
  run(5, { created_at: '2026-12-18T09:00:00Z' }),
  run(4, { ...pr, created_at: '2026-12-17T10:00:00Z' }),
  run(3, { ...pr, created_at: '2026-12-17T09:00:00Z', branch: 'feat/cart' }),
  run(2, { repo: 'o/api', created_at: '2026-12-16T10:00:00Z', branch: 'fix/lock', ref_class: 'pr' }),
  run(1, { created_at: '2026-12-15T10:00:00Z', conclusion: 'success' }),
]

const report = readFailures({
  causes: [
    { kind: 'test', repo: 'o/shop', tool: 'jest', title: 'rounds the tax failed', test: 'rounds the tax' },
    { kind: 'infra', title: 'Runner lost communication with GitHub' },
    { kind: 'gate', repo: 'o/shop', title: 'ci-ok failed because a job failed' },
    { kind: 'lint', repo: 'o/api', tool: 'eslint', title: '=cmd|unused', message: 'a, "quoted" message' },
  ],
  runs: [
    {
      repo: 'o/shop',
      id: 5,
      attempt: 1,
      read: true,
      jobs: [
        { name: 'unit (1)', step: 'Run npm test' },
        { name: 'ci-ok', step: 'Check' },
      ],
      hits: [
        { cause: 2, jobs: ['ci-ok'] },
        { cause: 0, jobs: ['unit (1)'] },
      ],
    },
    {
      repo: 'o/shop',
      id: 4,
      attempt: 1,
      read: true,
      jobs: [{ name: 'unit (1)', step: 'Run npm test' }],
      hits: [{ cause: 0, jobs: ['unit (1)'], flaky: true }],
    },
    { repo: 'o/shop', id: 3, attempt: 1, read: false },
    {
      repo: 'o/api',
      id: 2,
      attempt: 1,
      read: true,
      jobs: [{ name: 'unit (1)' }],
      hits: [
        { cause: 1, jobs: ['unit (1)'] },
        { cause: 3, jobs: ['unit (1)'] },
        { cause: 99, jobs: ['unit (1)'] },
      ],
    },
  ],
})

const rows = rowsOf(runs, report)

const filter = (query: string): FailFilter => readFailFilter(new URLSearchParams(query))

const ids = (list: { run: RunSummary }[]): number[] => list.map((r) => r.run.id)

const broken = (rule: string, title: string, file: string, over: Record<string, unknown> = {}) => ({
  kind: 'lint',
  repo: 'o/shop',
  tool: 'go vet',
  rule,
  title: `${rule}: ${title}`,
  message: `${rule}: ${title}`,
  file,
  ...over,
})

const linted = (causes: Record<string, unknown>[], hits: number[][]) =>
  rowsOf(
    hits.map((_, i) => run(20 - i, { created_at: `2026-12-${18 - i}T09:00:00Z` })),
    readFailures({
      causes,
      runs: hits.map((list, i) => ({
        repo: 'o/shop',
        id: 20 - i,
        attempt: 1,
        read: true,
        hits: list.map((cause) => ({ cause, jobs: ['lint'], lines: [cause + 10 * (i + 1)] })),
      })),
    }),
  )

const comments = [
  broken('doc-comment', 'doc comment on pages', 'jobs.go'),
  broken('doc-comment', 'doc comment on jobs', 'jobs.go'),
  broken('doc-comment', 'doc comment on runs', 'api.go'),
]

const inFile = (file: string) => ({
  kind: 'build',
  repo: 'o/shop',
  title: 'time.Now: use the clock',
  file,
})

describe('rowsOf', () => {
  it('joins every failed run with its causes, newest first', () => {
    expect(ids(rows)).toEqual([5, 4, 3, 2])
    expect(rows.map((r) => r.kind)).toEqual(['test', 'flaky', 'unread', 'lint'])
  })

  it('takes the cause itself over the gate job that only repeats it', () => {
    expect(rows[0]?.kind).toBe('test')
  })

  it('marks only the newest run of a workflow that is red on the default branch', () => {
    expect(ids(rows.filter((r) => r.red))).toEqual([5])
    const fixed = rowsOf(
      [run(6, { conclusion: 'success', created_at: '2026-12-18T12:00:00Z' }), ...runs],
      report,
    )
    expect(fixed.some((r) => r.red)).toBe(false)
  })

  it('lists the runs as not read when the server knows nothing of them', () => {
    expect(rowsOf(runs, undefined).map((r) => r.kind)).toEqual(['unread', 'unread', 'unread', 'unread'])
  })
})

describe('causesOf', () => {
  const causes = causesOf(rows)

  it('counts the runs, branches and pull requests a cause hits', () => {
    const tax = causes[0]
    expect(tax?.cause.test).toBe('rounds the tax')
    expect([tax?.rows.length, tax?.branches, tax?.prs]).toEqual([2, 2, 1])
    expect(tax?.jobs).toEqual(['unit (1)'])
  })

  it('calls a cause flaky only when each of its runs also passed', () => {
    expect(causes[0]?.kind).toBe('test')
    expect(causesOf(rows.filter((r) => r.run.id === 4))[0]?.kind).toBe('flaky')
  })

  it('joins what was found in several files, and counts a run once', () => {
    const found = causesOf(
      rowsOf(
        [run(5)],
        readFailures({
          causes: ['a.go', 'b.go', 'a.go'].map(inFile),
          runs: [
            {
              repo: 'o/shop',
              id: 5,
              attempt: 1,
              read: true,
              hits: [
                { cause: 0, jobs: ['lint'] },
                { cause: 1, jobs: ['lint'] },
                { cause: 2, jobs: ['build'] },
              ],
            },
          ],
        }),
      ),
    )
    expect(found.map((c) => [c.files, c.jobs, c.rows.length])).toEqual([
      [['a.go', 'b.go'], ['lint', 'build'], 1],
    ])
  })

  it('is one line for a rule that several places break, and counts each place once', () => {
    const found = causesOf(
      linted(comments, [
        [0, 1],
        [0, 2],
      ]),
    )
    expect(found.map((c) => [c.name, c.title, c.rows.length])).toEqual([
      ['doc-comment, 3 places in 2 files', 'doc-comment, 3 places in 2 files', 2],
    ])
    expect(found[0]?.places.map((p) => [p.file, p.lines])).toEqual([
      ['api.go', [22]],
      ['jobs.go', [10]],
      ['jobs.go', [11]],
    ])
  })

  it('keeps the words of a rule that one place breaks', () => {
    const [cause] = causesOf(linted(comments.slice(0, 1), [[0], [0]]))
    expect(cause?.name).toBe('doc-comment: doc comment on pages')
    expect(cause?.places).toEqual([])
  })

  it('tells rules, tools and errors without a rule apart', () => {
    const found = causesOf(
      linted(
        [
          broken('unused', 'a is unused', 'a.go'),
          broken('unused', 'b is unused', 'a.go', { tool: 'golangci-lint' }),
          broken('errcheck', 'c is unchecked', 'a.go'),
          broken('', 'undefined: d', 'a.go', { kind: 'build', title: 'undefined: d' }),
          broken('', 'undefined: e', 'a.go', { kind: 'build', title: 'undefined: e' }),
        ],
        [[0, 1, 2, 3, 4]],
      ),
    )
    expect(found).toHaveLength(5)
  })

  it('puts the gate that repeats other failures last', () => {
    expect(causes.at(-1)?.cause.kind).toBe('gate')
  })
})

describe('mostOf', () => {
  it('counts a job once per run and keeps the repositories apart', () => {
    expect(mostOf(rows, 'jobs').map((r) => [r.id, r.value])).toEqual([
      ['o/shop:unit (1)', 2],
      ['o/api:unit (1)', 1],
      ['o/shop:ci-ok', 1],
    ])
  })

  it('leaves out a step or a test nobody named', () => {
    expect(mostOf(rows, 'steps').map((r) => r.id)).toEqual(['o/shop:Run npm test', 'o/shop:Check'])
    expect(mostOf(rows, 'tests').map((r) => r.label)).toEqual(['rounds the tax'])
  })
})

describe('when runs fail', () => {
  it('reads the weekday and the hour on the clock of the zone', () => {
    const friday = rows[0]
    expect(friday && slotOf(friday, 'UTC')).toBe('4-9')
    expect(friday && slotOf(friday, 'America/Sao_Paulo')).toBe('4-6')
    expect(rhythmOf(rows, 'UTC')[4]?.[9]).toBe(1)
    expect(
      rhythmOf(rows, 'UTC')
        .flat()
        .reduce((a, b) => a + b, 0),
    ).toBe(4)
  })

  it('stacks the kinds by day and loses no run at the edges', () => {
    const from = Date.parse('2026-12-16T12:00:00Z')
    const stack = stackOf(rows, { from, to: Date.parse('2026-12-18T08:00:00Z') + 2 * DAY }, 'UTC')
    expect(stack.size).toBe(DAY)
    expect(stack.axis.from).toBe(Date.parse('2026-12-16T00:00:00Z'))
    expect(stack.series.map((s) => s.key)).toEqual(['test', 'lint', 'flaky', 'unread'])
    expect(stack.series.flatMap((s) => s.values).reduce<number>((a, b) => a + (b ?? 0), 0)).toBe(4)
  })

  it('cuts a short range in steps under a day', () => {
    const to = Date.parse('2026-12-18T10:00:00Z')
    expect(stackOf(rows, { from: to - 6 * HOUR, to }, 'UTC').size).toBeLessThan(DAY)
  })
})

describe('the filters of the page', () => {
  it('come from the address and ignore what they do not know', () => {
    const f = filter('view=runs&kind=lint&kind=nope&red=1&over=hours&by=steps&slot=4-9&most=o%2Fshop%3Ax')
    expect(f).toEqual({
      view: 'runs',
      kinds: ['lint'],
      red: true,
      over: 'hours',
      by: 'steps',
      slot: '4-9',
      most: 'o/shop:x',
    })
    expect(filter('slot=7-1&view=x&over=y&by=z')).toEqual(filter(''))
    expect(filter('slot=1-24').slot).toBe('')
  })

  it('go back to the address and leave nothing behind at their defaults', () => {
    const q = new URLSearchParams('other=1')
    writeFailFilter(q, { view: 'runs', kinds: ['test', 'flaky'], red: true, slot: '4-9' })
    expect(q.toString()).toBe('other=1&view=runs&red=1&slot=4-9&kind=test&kind=flaky')
    writeFailFilter(q, { view: 'causes', kinds: [], red: false, slot: '' })
    expect(q.toString()).toBe('other=1')
  })

  it('narrow the runs, except by the one a chart sets', () => {
    expect(ids(filterRows(rows, filter('kind=flaky'), 'UTC'))).toEqual([4])
    expect(ids(filterRows(rows, filter('red=1'), 'UTC'))).toEqual([5])
    expect(ids(filterRows(rows, filter('slot=4-9'), 'UTC'))).toEqual([5])
    expect(ids(filterRows(rows, filter('slot=4-9'), 'UTC', 'slot'))).toEqual([5, 4, 3, 2])
    expect(ids(filterRows(rows, filter('most=o/shop:ci-ok'), 'UTC'))).toEqual([5])
    expect(ids(filterRows(rows, filter('most=o/shop:ci-ok'), 'UTC', 'most'))).toEqual([5, 4, 3, 2])
  })

  it('count as filters only when they hide a run', () => {
    expect(isFailFiltered(filter('view=runs&over=hours&by=tests'))).toBe(false)
    expect(isFailFiltered(filter('red=1'))).toBe(true)
  })
})

describe('the files', () => {
  it('hold one line per run and per cause, with formulas made harmless', () => {
    const runLines = failedRunsCsv(rows).trimEnd().split('\r\n')
    expect(runLines).toHaveLength(5)
    expect(runLines[1]).toContain('o/shop,ci,5,1')
    const causeLines = causesCsv(causesOf(rows))
    expect(causeLines).toContain("'=cmd|unused")
    expect(causeLines).toContain('"a, ""quoted"" message"')
  })

  it('name every place of a rule in its line', () => {
    const line = causesCsv(causesOf(linted(comments, [[0, 1, 2]]))).split('\r\n')[1]
    expect(line).toContain('"doc-comment, 3 places in 2 files"')
    expect(line).toContain('api.go:12 jobs.go:10 jobs.go:11')
  })
})
