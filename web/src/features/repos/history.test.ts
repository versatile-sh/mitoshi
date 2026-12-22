import { describe, expect, it } from 'vite-plus/test'
import {
  changeOf,
  isSlower,
  joinHistories,
  slotEdges,
  slotLabel,
  slotTitle,
  type HistoryWindow,
  type RepoHistory,
} from './history'

const DAY = 86_400
const days: HistoryWindow = { since: '2026-12-04T00:00:00Z', slot_s: DAY, slots: 15 }

const of = (main: Partial<RepoHistory['main']>): RepoHistory => ({
  finished: [1, 3],
  failed: [0, 2],
  p50_s: [100, null],
  main: { workflow: 'ci', runs: 4, p50_s: 100, ...main },
})

describe('changeOf', () => {
  it('compares the newer half of the runs with the older half', () => {
    expect(changeOf(of({ before_s: 100, after_s: 125 }))).toEqual({ pct: 25, before: 100, after: 125 })
  })

  it('says nothing while one of the halves is missing', () => {
    expect(changeOf(undefined)).toBeNull()
    expect(changeOf(of({}))).toBeNull()
    expect(changeOf(of({ before_s: 0, after_s: 10 }))).toBeNull()
  })
})

describe('isSlower', () => {
  it('needs a tenth and ten seconds', () => {
    expect(isSlower(of({ before_s: 100, after_s: 110 }))).toBe(true)
    expect(isSlower(of({ before_s: 100, after_s: 109 }))).toBe(false)
    expect(isSlower(of({ before_s: 20, after_s: 29 }))).toBe(false)
    expect(isSlower(of({ before_s: 100, after_s: 60 }))).toBe(false)
  })
})

describe('joinHistories', () => {
  it('adds the slots of every repository and keeps failed apart from the rest', () => {
    expect(joinHistories([of({}), { ...of({}), finished: [2, 0], failed: [1, 0] }], 3)).toEqual({
      failed: [1, 2, 0],
      passed: [2, 1, 0],
    })
  })
})

describe('the slots of a window', () => {
  it('start at the moment of the window and follow each other', () => {
    expect(slotEdges(days, 1)).toEqual({
      from: Date.parse('2026-12-05T00:00:00Z'),
      to: Date.parse('2026-12-06T00:00:00Z'),
    })
  })

  it('are named by their length', () => {
    expect(slotLabel(days)).toBe('By day')
    expect(slotLabel({ ...days, slot_s: 6 * 3600 })).toBe('By 6 hours')
    expect(slotLabel({ ...days, slot_s: 300 })).toBe('By 5 minutes')
    expect(slotLabel({ ...days, slot_s: 14 * DAY })).toBe('By 2 weeks')
    expect(slotLabel(undefined)).toBe('Over time')
  })

  it('keep the UTC day they were cut at in every time zone', () => {
    expect(slotTitle(days, 0, 'America/Los_Angeles')).toBe(slotTitle(days, 0, 'Asia/Tokyo'))
    expect(slotTitle(days, 0, 'UTC')).toContain('Dec 4')
    expect(slotTitle({ ...days, slot_s: 7 * DAY }, 0, 'UTC')).toMatch(/Dec 4.* to .*Dec 10/)
  })
})
