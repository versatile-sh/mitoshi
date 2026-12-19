import { describe, expect, it } from 'vite-plus/test'
import { exportName, exportNote, querySlug, toNdjson, toText } from './exportLines'
import type { LogLine } from './types'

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

describe('toNdjson', () => {
  it('writes one parseable object per line and ends with a newline', () => {
    const out = toNdjson([line({}), line({ text: 'a\nb', level: 'error' })])
    const rows = out.trimEnd().split('\n')
    expect(rows).toHaveLength(2)
    expect(JSON.parse(rows[1] ?? '')).toMatchObject({ text: 'a\nb', level: 'error' })
    expect(out.endsWith('\n')).toBe(true)
    expect(toNdjson([])).toBe('')
  })
})

describe('toText', () => {
  it('writes the time, level, place and text and indents further lines', () => {
    const out = toText([line({ level: 'warn', text: 'slow\nstack' })])
    expect(out).toBe('2026-12-18T15:10:00Z WARN  o/vtc ci#123 test (1) / Run tests: slow\n    stack\n')
  })
})

describe('exportName', () => {
  it('slugs the query and writes the time without colons', () => {
    const now = Date.parse('2026-12-18T15:10:05.123Z')
    expect(exportName('level:error job:"test (2)"', 'ndjson', now)).toBe(
      'mitoshi-logs-level-error-job-test-2-2026-12-18T15-10-05Z.ndjson',
    )
    expect(exportName('', 'txt', now)).toBe('mitoshi-logs-all-2026-12-18T15-10-05Z.txt')
  })

  it('caps a long query and never ends the slug with a dash', () => {
    const slug = querySlug(`${'a'.repeat(39)} tail`)
    expect(slug.length).toBeLessThanOrEqual(40)
    expect(slug.endsWith('-')).toBe(false)
  })
})

describe('exportNote', () => {
  it('says how many lines are exported out of how many match', () => {
    expect(exportNote(50, 50)).toBe('Exports all 50 lines.')
    expect(exportNote(1, 1)).toBe('Exports all 1 line.')
    expect(exportNote(50, 80)).toContain('50 of 80 lines')
  })
})
