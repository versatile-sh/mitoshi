import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/queue/plan.json'
import { aroundNeed, hasHeat, needed, offsetMinutes, readQueuePlan, verdictOf, type Capacity } from './plan'

const capacity = (now: number | null, waits: number[]): Capacity => ({
  label: 'linux',
  kind: 'self_hosted',
  jobs: 40,
  now,
  source: now === null ? null : 'online',
  startS: 5,
  measuredP95: 90,
  replayP95: 88,
  busiest: 9,
  curve: waits.map((p95, i) => ({ runners: i + 1, p50: 0, p95 })),
  atLeast: false,
})

describe('needed', () => {
  it('is the fewest runners that keep the target', () => {
    expect(needed(capacity(2, [600, 120, 60, 10]), 60)).toBe(3)
  })
  it('is nothing when a runner takes longer than the target to start', () => {
    expect(needed(capacity(2, [600, 120, 90]), 60)).toBeNull()
  })
})

describe('verdictOf', () => {
  it('says that the need may be higher when some runs were not read', () => {
    expect(verdictOf({ ...capacity(2, [600, 120, 60]), atLeast: true }, 60).text).toBe('1 or more')
  })
  it('says how many machines more are needed, none, or that they would not help', () => {
    expect(verdictOf(capacity(2, [600, 120, 60]), 60)).toEqual({ text: '1', tone: 'warn' })
    expect(verdictOf(capacity(3, [600, 120, 60]), 60)).toEqual({ text: 'none', tone: 'neutral' })
    expect(verdictOf(capacity(null, [60]), 60).text).toBe('none')
    expect(verdictOf(capacity(3, [600]), 60).text).toBe('would not help')
  })
})

describe('aroundNeed', () => {
  const long = capacity(
    20,
    Array.from({ length: 40 }, (_, i) => 1000 - i * 40),
  )
  it('shows a few numbers of runners with today and the need among them', () => {
    const shown = aroundNeed(long, 100).map((p) => p.runners)
    expect(shown).toHaveLength(10)
    expect(shown).toContain(20)
    expect(shown).toContain(needed(long, 100))
  })
  it('stays inside the curve', () => {
    expect(aroundNeed(capacity(1, [10]), 60)).toHaveLength(1)
    expect(aroundNeed(capacity(null, []), 60)).toEqual([])
  })
})

describe('offsetMinutes', () => {
  const winter = Date.UTC(2026, 11, 20, 12)
  it('is the offset of the zone at that moment, whatever its minutes', () => {
    expect(offsetMinutes(winter, 'UTC')).toBe(0)
    expect(offsetMinutes(winter, 'America/Sao_Paulo')).toBe(-180)
    expect(offsetMinutes(winter, 'Asia/Kolkata')).toBe(330)
    expect(offsetMinutes(winter, 'Europe/Berlin')).toBe(60)
    expect(offsetMinutes(Date.UTC(2026, 6, 1), 'Europe/Berlin')).toBe(120)
  })
  it('never passes what the server takes', () => {
    expect(offsetMinutes(winter, 'Pacific/Kiritimati')).toBe(840)
  })
})

describe('readQueuePlan', () => {
  it('reads the sample with a week of 24 hours and labels that name their source', () => {
    const plan = readQueuePlan(demo)
    expect(plan.heat.jobs).toHaveLength(7)
    expect(plan.heat.jobs.every((row) => row.length === 24)).toBe(true)
    expect(hasHeat(plan.heat)).toBe(true)
    for (const c of plan.capacity) expect(c.now === null).toBe(c.source === null)
  })
  it('reads a broken answer as an empty plan', () => {
    const plan = readQueuePlan({ heat: { jobs: [1, null] }, capacity: [{ now_source: 'guess' }] })
    expect(hasHeat(plan.heat)).toBe(false)
    expect(plan.capacity[0]).toMatchObject({ source: null, now: null, curve: [] })
  })
})
