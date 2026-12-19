import { describe, expect, it } from 'vite-plus/test'
import { REFRESH_CAP_MS, REFRESH_MIN_MS, createRefreshLock, settle } from './refreshLock'

const never = () => new Promise<void>(() => undefined)

const fakeClock = () => {
  let t = 0
  return { now: () => t, sleep: async (ms: number) => void (t += ms), at: () => t }
}

describe('settle', () => {
  describe('when the refetches end quickly', () => {
    it('still waits one full turn', async () => {
      const clock = fakeClock()
      await settle(() => new Set(), clock)
      expect(clock.at()).toBeGreaterThanOrEqual(REFRESH_MIN_MS)
      expect(clock.at()).toBeLessThan(REFRESH_MIN_MS + 200)
    })
  })

  describe('when a query never settles', () => {
    it('stops at the cap', async () => {
      const clock = fakeClock()
      await settle(() => new Set(['stuck']), clock)
      expect(clock.at()).toBeGreaterThanOrEqual(REFRESH_CAP_MS)
      expect(clock.at()).toBeLessThan(REFRESH_CAP_MS + 200)
    })
  })

  describe('when other queries start after the click', () => {
    it('ignores them', async () => {
      const clock = fakeClock()
      let calls = 0
      await settle(() => (calls++ === 0 ? new Set(['a']) : new Set(['b'])), clock)
      expect(clock.at()).toBeLessThan(REFRESH_MIN_MS + 200)
    })
  })
})

describe('createRefreshLock', () => {
  describe('with a refresh in flight', () => {
    it('ignores a second click', () => {
      const lock = createRefreshLock()
      let starts = 0
      expect(lock.run(() => starts++, never)).toBe(true)
      expect(lock.run(() => starts++, never)).toBe(false)
      expect(starts).toBe(1)
      expect(lock.isBusy()).toBe(true)
    })
  })

  describe('after the refresh settles', () => {
    it('accepts the next click', async () => {
      const lock = createRefreshLock()
      lock.run(
        () => undefined,
        () => Promise.resolve(),
      )
      await Promise.resolve()
      await Promise.resolve()
      expect(lock.isBusy()).toBe(false)
    })
  })
})
