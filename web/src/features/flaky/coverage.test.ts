import { describe, expect, it } from 'vite-plus/test'
import { coverageText, noneText, readText } from './coverage'
import type { FlakyCoverage } from './types'

const read = (over: Partial<FlakyCoverage> = {}): FlakyCoverage => ({
  runs_considered: 40,
  runs_scanned: 40,
  runs_with_reports: 7,
  runs_without_reports: 33,
  runs_failed: 0,
  skipped: [],
  truncated: false,
  globs: [],
  ...over,
})

describe('coverageText', () => {
  it('says how many of the runs had a report', () => {
    expect(coverageText(read())).toBe('7 of 40 runs had test results')
    expect(coverageText(read({ runs_scanned: 1, runs_with_reports: 1 }))).toBe('1 of 1 run had test results')
  })

  it('says what could not be read and what is still to come', () => {
    expect(coverageText(read({ truncated: true, runs_failed: 2, pending: 3 }))).toBe(
      '7 of 40 runs had test results, older runs were not read, 2 could not be read, 3 still loading',
    )
  })
})

describe('readText', () => {
  it('says how many runs were read, and of how many while some are still to come', () => {
    expect(readText(read())).toBe('40 runs read')
    expect(readText(read({ runs_scanned: 1 }))).toBe('1 run read')
    expect(readText(read({ runs_scanned: 12, pending: 28 }))).toBe('12 of 40 runs read')
  })
})

describe('noneText', () => {
  it('says that the runs with results have no flaky test', () => {
    expect(noneText(read())).toBe(
      '7 of 40 runs had test results, and no commit both failed and passed a test.',
    )
  })

  it('names the formats that are read only when a report has another one', () => {
    const none = noneText(
      read({
        skipped: [
          { reason: 'unknown_format', count: 15 },
          { reason: 'expired', count: 2 },
        ],
      }),
    )
    expect(none).toContain('15 more reports are in a format that this page does not read. It reads JUnit XML')
    expect(none).toContain('Reports left out: 2 expired.')
    expect(none).not.toContain('unknown')
    expect(noneText(read({ skipped: [{ reason: 'unknown_format', count: 1 }] }))).toContain(
      '1 more report is in a format',
    )
  })
})
