import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import {
  bucketize,
  bucketsFromHistogram,
  extent,
  facetValues,
  filterLines,
  firstLine,
  narrowByVariables,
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
    expect(b[0]?.to).toBe(b[1]?.from)
    expect((b[1]?.to ?? 0) - (b[1]?.from ?? 0)).toBe(60000)
  })
})
