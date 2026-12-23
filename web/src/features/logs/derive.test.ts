import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import {
  barsOf,
  bucketize,
  bucketsFromHistogram,
  bucketsOver,
  extent,
  facetValues,
  filterLines,
  firstLine,
  formatCount,
  loadedLabel,
  moreLabel,
  narrowByVariables,
  rebin,
  runOf,
  splitFacet,
  stampOf,
  timeOfDay,
  type Bucket,
} from './derive'
import type { LogLine } from './types'
import { isLogLine, readLogLines, readLogSearch } from './types'

const line = (over: Partial<LogLine>): LogLine => ({
  t: '2026-12-18T15:10:00Z',
  repo: 'o/vtc',
  workflow: 'ci',
  run_id: 123,
  attempt: 1,
  job: 'test (1)',
  step: 'Run tests',
  level: 'info',
  text: 'all good',
  ...over,
})

const lines = [
  line({ text: 'all good' }),
  line({ level: 'error', text: 'FAIL TestX', job: 'test (2)' }),
  line({ level: 'warn', text: 'slow package', step: 'Install', repo: 'o/web', workflow: 'lint', run_id: 9 }),
]

describe('filterLines', () => {
  it.each([
    ['', 3],
    ['fail', 1],
    ['level:error', 1],
    ['level:error level:warn', 2],
    ['-level:info', 2],
    ['repo:vtc', 2],
    ['repo:vtc job:"test (2)"', 1],
    ['run:9', 1],
    ['"slow package" level:warn', 1],
    ['good slow', 0],
    ['-fail -slow', 1],
    ['level:err', 0],
  ])('%j keeps %i lines', (query, count) => {
    expect(filterLines(lines, query)).toHaveLength(count)
  })
})

describe('narrowByVariables', () => {
  it('keeps every line without variables and narrows by repo and workflow otherwise', () => {
    expect(narrowByVariables(lines, readVariables(''))).toHaveLength(3)
    expect(narrowByVariables(lines, readVariables('?var-repo=o/web'))).toHaveLength(1)
    expect(narrowByVariables(lines, readVariables('?var-workflow=ci'))).toHaveLength(2)
  })
})

describe('facetValues', () => {
  it('counts values, most frequent first, then alphabetically, up to the limit', () => {
    expect(facetValues(lines, 'level', 2)).toEqual([
      { value: 'error', count: 1 },
      { value: 'info', count: 1 },
    ])
    expect(facetValues(lines, 'repo', 5)[0]).toEqual({ value: 'o/vtc', count: 2 })
    expect(facetValues(lines, 'run', 5).map((v) => v.value)).toEqual(['123', '9'])
  })
})

const at = (s: number, level: LogLine['level'] = 'info') =>
  line({ t: new Date(Date.parse('2026-12-18T15:00:00Z') + s * 1000).toISOString(), level })

describe('bucketize', () => {
  it('counts lines and errors per bucket and ignores lines outside the range', () => {
    const from = Date.parse('2026-12-18T15:00:00Z')
    const b = bucketize([at(5), at(6, 'error'), at(55), at(120)], from, from + 60_000, 6)
    expect(b.map((x) => x.total)).toEqual([2, 0, 0, 0, 0, 1])
    expect(b.map((x) => x.errors)).toEqual([1, 0, 0, 0, 0, 0])
  })

  it('puts a line on the end edge in the last bucket', () => {
    const from = Date.parse('2026-12-18T15:00:00Z')
    expect(bucketize([at(60)], from, from + 60_000, 4)[3]?.total).toBe(1)
  })
})

describe('extent', () => {
  it('spans the lines and never collapses', () => {
    expect(extent([])).toEqual({ from: 0, to: 1 })
    const one = extent([line({})])
    expect(one.to).toBeGreaterThan(one.from)
  })
})

describe('firstLine', () => {
  it('splits the head from the count of further lines', () => {
    expect(firstLine('a\nb\nc')).toEqual({ head: 'a', more: 2 })
    expect(firstLine('a')).toEqual({ head: 'a', more: 0 })
  })
})

describe('readLogLines', () => {
  it('keeps only valid lines', () => {
    expect(readLogLines([line({}), { t: 'x' }, null])).toHaveLength(1)
    expect(readLogLines({ nope: true })).toEqual([])
    expect(isLogLine({ ...line({}), level: 'debug' })).toBe(false)
  })
})

describe('readLogSearch', () => {
  it('reads the contract object', () => {
    const r = readLogSearch({
      lines: [line({}), { t: 'x' }],
      total: 40,
      histogram: [{ t: '2026-12-18T15:00:00Z', count: 3, errors: 1 }, { t: 'bad' }],
      fields: { job: [{ value: 'test', count: 3 }, { value: 1 }] },
      coverage: { source: 'cache', runs_scanned: 5, jobs_searched: 4, jobs_not_cached: 1, truncated: false },
    })
    expect(r.lines).toHaveLength(1)
    expect(r.total).toBe(40)
    expect(r.histogram).toHaveLength(1)
    expect(r.fields['job']).toEqual([{ value: 'test', count: 3 }])
    expect(r.coverage).toMatchObject({ jobs_searched: 4, jobs_not_cached: 1 })
  })

  it('accepts a bare array of lines as the demo fixture', () => {
    const r = readLogSearch([line({})])
    expect(r).toMatchObject({ total: 1, histogram: [], fields: {}, coverage: null })
  })
})

describe('bucketsFromHistogram', () => {
  it('maps counts and gives each bucket an end', () => {
    const b = bucketsFromHistogram([
      { t: '2026-12-18T15:00:00Z', count: 2, errors: 1 },
      { t: '2026-12-18T15:01:00Z', count: 0, errors: 0 },
    ])
    expect(b.map((x) => x.total)).toEqual([2, 0])
    expect(b[0]?.end).toBe(b[1]?.start)
    expect((b[1]?.end ?? 0) - (b[1]?.start ?? 0)).toBe(60000)
  })
})

const T0 = Date.parse('2026-12-18T15:00:00Z')
const MIN = 60_000

const bucket = (i: number, size: number, total = 0, errors = 0): Bucket => ({
  start: T0 + i * size,
  end: T0 + (i + 1) * size,
  total,
  errors,
})

describe('bucketsOver', () => {
  it('uses one round width and starts on a clock boundary of the zone', () => {
    const b = bucketsOver([], T0 + 7 * MIN, T0 + 67 * MIN, 'UTC')
    const widths = new Set(b.map((x) => x.end - x.start))
    expect(widths.size).toBe(1)
    expect([...widths][0]).toBe(2 * MIN)
    expect((b[0]?.start ?? 1) % (2 * MIN)).toBe(0)
    expect(b[b.length - 1]?.end ?? 0).toBeGreaterThanOrEqual(T0 + 67 * MIN)
  })

  it('shows empty buckets as zero and counts every line in range once', () => {
    const inRange = [at(5), at(65, 'error'), at(3000)]
    const b = bucketsOver([...inRange, at(-600), at(99_999)], T0, T0 + 3600_000, 'UTC')
    expect(b.reduce((n, x) => n + x.total, 0)).toBe(3)
    expect(b.reduce((n, x) => n + x.errors, 0)).toBe(1)
    expect(b.filter((x) => x.total === 0).length).toBeGreaterThan(b.length / 2)
  })

  it('keeps a day range at thirty minutes and a month at one day', () => {
    expect(bucketsOver([], T0, T0 + 24 * 3600_000, 'UTC')[0]?.end).toBe(T0 + 30 * MIN)
    const month = bucketsOver([], T0, T0 + 30 * 86_400_000, 'UTC')
    expect(month.length).toBeLessThanOrEqual(49)
    expect((month[0]?.end ?? 0) - (month[0]?.start ?? 0)).toBe(86_400_000)
  })

  it('never returns an empty chart for an empty range', () => {
    expect(bucketsOver([], T0, T0, 'UTC').length).toBeGreaterThan(0)
  })
})

const DAY = 24 * 3600_000

const served = (n: number, start: number, width: number): Bucket[] =>
  Array.from({ length: n }, (_, i) => ({
    start: start + i * width,
    end: start + (i + 1) * width,
    total: i + 1,
    errors: i % 3 === 0 ? 1 : 0,
  }))

describe('rebin', () => {
  it('keeps every line and error and gives the buckets one round width over the range', () => {
    const width = (23 * 3600_000) / 48
    const input = served(48, T0 - DAY, width)
    const out = rebin(input, T0 - DAY, T0, 'UTC')
    expect(out.reduce((n, b) => n + b.total, 0)).toBe(input.reduce((n, b) => n + b.total, 0))
    expect(out.reduce((n, b) => n + b.errors, 0)).toBe(input.reduce((n, b) => n + b.errors, 0))
    expect(new Set(out.map((b) => b.end - b.start))).toEqual(new Set([30 * MIN]))
    expect(out[0]?.start ?? Infinity).toBeLessThanOrEqual(T0 - DAY)
    expect(out[out.length - 1]?.end ?? 0).toBeGreaterThanOrEqual(T0)
  })

  it('draws matches clustered in the first hour as a spike followed by empty buckets up to the end', () => {
    const input = served(48, T0 - DAY, 75_000)
    const out = rebin(input, T0 - DAY, T0, 'UTC')
    expect(out.reduce((n, b) => n + b.total, 0)).toBe(input.reduce((n, b) => n + b.total, 0))
    expect(out.slice(4).every((b) => b.total === 0)).toBe(true)
    expect(out[out.length - 1]?.end ?? 0).toBeGreaterThanOrEqual(T0)
  })

  it('keeps buckets that fall outside the range on its edges', () => {
    const out = rebin(served(2, T0 - 5 * 3600_000, 2 * 3600_000), T0, T0 + 3600_000, 'UTC')
    expect(out.reduce((n, b) => n + b.total, 0)).toBe(3)
  })
})

describe('timeOfDay', () => {
  it('reads the clock of the given zone', () => {
    const ms = Date.parse('2026-12-18T15:10:05Z')
    expect(timeOfDay(ms, true, 'UTC')).toBe('15:10:05')
    expect(timeOfDay(ms, false, 'UTC')).toBe('15:10')
    expect(timeOfDay(ms, false, 'America/Sao_Paulo')).toBe('12:10')
  })
})

describe('stampOf', () => {
  it('names the day and the second of the given zone', () => {
    const ms = Date.parse('2026-12-18T01:10:05Z')
    expect(stampOf(ms, 'UTC')).toBe('Dec 18, 01:10:05')
    expect(stampOf(ms, 'America/Sao_Paulo')).toBe('Dec 17, 22:10:05')
  })
})

describe('the counts of a list', () => {
  it('say how many lines are here, and of how many when more match', () => {
    expect(loadedLabel(93, 93)).toBe('93')
    expect(loadedLabel(1000, 48_213)).toBe(`${formatCount(1000)} of ${formatCount(48_213)}`)
  })

  it('tell one further line from several', () => {
    expect(moreLabel(1)).toBe('+1 line')
    expect(moreLabel(2)).toBe('+2 lines')
  })
})

const seriesOf = (b: Bucket): string[] => barsOf([b]).series.map((s) => s.label)

describe('barsOf', () => {
  it('puts the other lines of a bucket on top of its errors and says the total of each', () => {
    const bars = barsOf([bucket(0, MIN, 5, 2), bucket(1, MIN, 1, 0)])
    expect(bars.axis).toEqual({ from: T0, to: T0 + 2 * MIN })
    expect(bars.size).toBe(MIN)
    expect(bars.series.map((s) => [s.label, s.values, s.total])).toEqual([
      ['Errors', [2, 0], '2'],
      ['Other lines', [3, 1], '4'],
    ])
  })

  it('leaves out what no line is', () => {
    expect(seriesOf(bucket(0, MIN, 5, 5))).toEqual(['Errors'])
    expect(seriesOf(bucket(0, MIN, 5, 0))).toEqual(['Other lines'])
  })
})

describe('runOf', () => {
  it('leads to the job that wrote the line, in its attempt', () => {
    const to = runOf(line({ attempt: 2, job_id: 9 }))
    expect(to).toContain('/o/vtc/')
    expect(to).toContain('123')
    expect(to).toContain('9')
    expect(to).not.toBe(runOf(line({ attempt: 1, job_id: 9 })))
  })

  it('leads to the line in the log of the job where its number is known', () => {
    expect(runOf(line({ job_id: 9, n: 88 }))).toMatch(/\?tab=jobs&job=9&line=88&pane=logs$/)
    expect(runOf(line({ job_id: 9 }), 90)).toContain('line=90')
    expect(runOf(line({ job_id: 9 }))).not.toContain('line=')
  })
})

describe('splitFacet', () => {
  const values = Array.from({ length: 9 }, (_, i) => ({ value: `v${i}`, count: 9 - i }))

  it('shows the top values and counts the ones behind show more', () => {
    expect(splitFacet(values, false)).toMatchObject({ more: 4 })
    expect(splitFacet(values, false).shown).toHaveLength(5)
  })

  it('shows every value once expanded and never offers more for a short list', () => {
    expect(splitFacet(values, true).shown).toHaveLength(9)
    expect(splitFacet(values.slice(0, 3), false)).toEqual({ shown: values.slice(0, 3), more: 0 })
  })
})
