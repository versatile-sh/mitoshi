import { describe, expect, it } from 'vite-plus/test'
import { isQueueReport } from '../../model/guards'
import type { QueueReport } from '../../model/types'
import { kindLabel, saturated, skippedLine, waitTone } from './queue'

const report: QueueReport = {
  labels: [
    {
      label: 'arc:build',
      kind: 'arc',
      jobs: 4,
      wait_p50_s: 20,
      wait_p95_s: 320,
      wait_max_s: 320,
      exec_p50_s: 30,
      exec_p95_s: 40,
    },
    {
      label: 'linux',
      kind: 'github-hosted',
      jobs: 9,
      wait_p50_s: 2,
      wait_p95_s: 8,
      wait_max_s: 9,
      exec_p50_s: 60,
      exec_p95_s: 90,
    },
  ],
  repos: [{ repo: 'o/r', jobs: 13, wait_p50_s: 4, wait_p95_s: 300, wait_max_s: 320 }],
  saturation: {
    since: '2026-12-01T00:00:00Z',
    until: '2026-12-02T00:00:00Z',
    bucket_s: 1800,
    series: [],
    runners_online: null,
  },
  skipped: { unstarted: 2, invalid: 1 },
  runners: { read: 0, unavailable: 1, reason: 'the token cannot list self-hosted runners (HTTP 403)' },
  coverage: { runs_considered: 3, runs_analysed: 3, runs_failed: 0, truncated: false },
}

describe('queue helpers', () => {
  it('tones the p95 wait by how long it is', () => {
    expect([waitTone(5), waitTone(60), waitTone(300)]).toEqual(['ok', 'warn', 'danger'])
  })
  it('names the labels at or above a minute of p95 wait', () => {
    expect(saturated(report)).toEqual(['arc:build'])
  })
  it('names every runner kind', () => {
    expect(kindLabel('arc')).toBe('ARC scale set')
    expect(kindLabel('larger')).toBe('Larger')
  })
  it('says what was left out, or nothing', () => {
    expect(skippedLine(report.skipped)).toBe(
      'Left out of the percentiles: 2 never started, 1 with unusable timestamps.',
    )
    expect(skippedLine({ unstarted: 0, invalid: 0 })).toBe('')
  })
  it('accepts the server answer and rejects a broken one', () => {
    expect(isQueueReport(report)).toBe(true)
    expect(isQueueReport({ ...report, labels: [{ label: 'x' }] })).toBe(false)
    expect(isQueueReport({ ...report, saturation: { ...report.saturation, runners_online: 'many' } })).toBe(
      false,
    )
  })
})
