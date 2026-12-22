import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import { runOf } from '../shares/fixture'
import { HELD_PER_REPO, mayHaveRhythm, rhythmOf } from './rhythm'

const HOUR = 3_600_000
const DAY = 24 * HOUR
const MONDAY = Date.UTC(2026, 11, 7)

const runs = (count: number, start: number, step: number, repo = 'o/a'): RunSummary[] =>
  Array.from({ length: count }, (_, i) =>
    runOf({ id: i, repo, created_at: new Date(start + i * step).toISOString() }),
  )

const week = { from: MONDAY, to: MONDAY + 7 * DAY }

const fleet = (perRepo: number, step: number): RunSummary[] =>
  ['o/a', 'o/b', 'o/c'].flatMap((repo) => runs(perRepo, MONDAY, step, repo))

describe('rhythmOf', () => {
  it('counts the runs of each hour of each weekday and names the busiest', () => {
    const steady = fleet(24, 7 * HOUR)
    const burst = runs(9, MONDAY + 2 * DAY + 15 * HOUR, 60_000, 'o/d')
    const all = [...steady, ...burst]
    const rhythm = rhythmOf(all, all, week, 'UTC')
    expect(rhythm?.values[0]?.slice(0, 8)).toEqual([3, 0, 0, 0, 0, 0, 0, 3])
    expect(rhythm?.busiest).toEqual({ day: 2, hour: 15 })
    expect(rhythm?.runs).toBe(81)
  })

  it('reads the clock of the reader', () => {
    const all = fleet(20, 7 * HOUR)
    expect(rhythmOf(all, all, week, 'America/Sao_Paulo')?.values[6]?.[21]).toBe(3)
  })

  it('takes whole weeks only, so no weekday is there more often than another', () => {
    const all = fleet(40, 7 * HOUR)
    const rhythm = rhythmOf(all, all, { from: MONDAY - 3 * DAY, to: MONDAY + 7 * DAY }, 'UTC')
    expect(rhythm?.weeks).toBe(1)
    expect(rhythm?.runs).toBe(all.filter((r) => Date.parse(r.created_at) <= MONDAY + 7 * DAY).length)
  })

  describe('says nothing', () => {
    it('about a range shorter than a week', () => {
      const all = fleet(40, HOUR)
      expect(rhythmOf(all, all, { from: MONDAY, to: MONDAY + 6 * DAY }, 'UTC')).toBeNull()
    })

    it('about a handful of runs', () => {
      const few = runs(49, MONDAY, 3 * HOUR)
      expect(rhythmOf(few, few, week, 'UTC')).toBeNull()
    })

    it('when the list of a busy repository was cut off inside the week', () => {
      const quiet = fleet(24, 7 * HOUR)
      const busy = runs(HELD_PER_REPO, MONDAY + 5 * DAY, 10 * 60_000, 'o/busy')
      const all = [...quiet, ...busy]
      expect(rhythmOf(all, all, week, 'UTC')).toBeNull()
      expect(rhythmOf(quiet, quiet, week, 'UTC')).not.toBeNull()
    })
  })
})

describe('mayHaveRhythm', () => {
  it('needs a whole week', () => {
    expect(mayHaveRhythm(week)).toBe(true)
    expect(mayHaveRhythm({ from: MONDAY, to: MONDAY + DAY })).toBe(false)
  })
})
