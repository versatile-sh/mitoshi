import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { compareVerdict, moveOf, oldestOf, overlayValues, previousSpan } from './compare'
import type { Bucket, Summary } from './derive'

const summary = (finished: number): Summary => ({
  runs: finished,
  running: 0,
  finished,
  timed: finished,
  failed: 0,
  failureRate: 0,
  p50: 10,
  p95: 20,
  queueP50: 1,
  costUsd: null,
})

const bucket = (start: number, end: number, p50: number | null): Bucket => ({
  start,
  end,
  runs: 1,
  finished: 1,
  timed: 1,
  failed: 0,
  p50,
  p95: p50,
  queueP50: null,
  costUsd: null,
})

describe('previousSpan', () => {
  it('is the same length and ends where the current window starts', () => {
    expect(previousSpan({ from: 1000, to: 1600 })).toEqual({ from: 400, to: 1000 })
  })
})

describe('compareVerdict', () => {
  const span = { from: 1000, to: 2000 }
  it('holds when both periods have enough runs and history reaches back', () => {
    expect(
      compareVerdict({ current: summary(8), previous: summary(6), previousSpan: span, oldestHeld: 500 }),
    ).toEqual({ ok: true })
  })
  it('refuses when the oldest held run is newer than the previous window start', () => {
    const v = compareVerdict({
      current: summary(30),
      previous: summary(0),
      previousSpan: span,
      oldestHeld: 1500,
    })
    expect(v.ok).toBe(false)
    expect(v.ok ? '' : v.reason).toContain('newest runs')
  })
  it('refuses with fewer than five finished runs on either side and says how many', () => {
    const low = compareVerdict({
      current: summary(4),
      previous: summary(9),
      previousSpan: span,
      oldestHeld: 1,
    })
    expect(low.ok).toBe(false)
    expect(low.ok ? '' : low.reason).toContain('this one has 4')
    const prior = compareVerdict({
      current: summary(9),
      previous: summary(2),
      previousSpan: span,
      oldestHeld: 1,
    })
    expect(prior.ok ? '' : prior.reason).toContain('previous one 2')
  })
  it('refuses when the server holds nothing', () => {
    const v = compareVerdict({
      current: summary(9),
      previous: summary(9),
      previousSpan: span,
      oldestHeld: null,
    })
    expect(v.ok).toBe(false)
  })
})

describe('moveOf', () => {
  it('has no move without both values', () => {
    expect(moveOf(null, 10, 'lower')).toBeNull()
    expect(moveOf(10, null, 'lower')).toBeNull()
  })
  it('reads a rise of a lower-is-better metric as worse', () => {
    expect(moveOf(120, 100, 'lower')).toEqual({ text: '+20%', dir: 'up', tone: 'warn' })
  })
  it('reads a drop of a lower-is-better metric as better', () => {
    expect(moveOf(50, 100, 'lower')).toEqual({ text: '−50%', dir: 'down', tone: 'ok' })
  })
  it('keeps a neutral metric neutral either way', () => {
    expect(moveOf(150, 100, 'neutral')?.tone).toBe('neutral')
    expect(moveOf(50, 100, 'neutral')?.tone).toBe('neutral')
  })
  it('calls a move under two percent flat', () => {
    expect(moveOf(101, 100, 'lower')).toEqual({ text: '±0%', dir: null, tone: 'neutral' })
  })
  it('cannot express a rise from zero as a percentage', () => {
    expect(moveOf(5, 0, 'lower')).toBeNull()
    expect(moveOf(0, 0, 'lower')?.text).toBe('±0%')
  })
})

describe('overlayValues', () => {
  it('lines each bucket up with the one a window earlier', () => {
    const current = [bucket(100, 200, 1), bucket(200, 300, 2), bucket(300, 400, 3)]
    const previous = [bucket(0, 100, 7), bucket(100, 200, null), bucket(200, 300, 9)]
    expect(overlayValues(current, previous, 100, (b) => b.p50)).toEqual([7, null, 9])
  })
  it('leaves a bucket empty when the previous window does not reach it', () => {
    expect(overlayValues([bucket(500, 600, 1)], [bucket(0, 100, 7)], 100, (b) => b.p50)).toEqual([null])
  })
})

const at = (iso: string): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  created_at: iso,
  duration_s: 1,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

describe('oldestOf', () => {
  it('is the earliest creation time or null', () => {
    expect(oldestOf([])).toBeNull()
    const runs = [at('2026-12-18T10:00:00Z'), at('2026-12-17T10:00:00Z')]
    expect(oldestOf(runs)).toBe(Date.parse('2026-12-17T10:00:00Z'))
  })
})
