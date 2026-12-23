import { useState, useSyncExternalStore } from 'react'
import { whileSeen } from './whileSeen'

type Clock = { subscribe: (hear: () => void) => () => void; read: () => number }

/** The tick for a reader of `relative()`, whose finest unit is a minute: a faster tick only re-renders what did not change. */
export const RELATIVE_TICK_MS = 60_000

/** One timer for everybody who follows the time at the same pace. `read` is its last turn, so a new reader draws nothing again. */
export const createClock = (resolutionMs: number): Clock => {
  const hearers = new Set<() => void>()
  let now = 0
  let turned = 0
  let stop: (() => void) | null = null
  const turn = (): void => {
    const at = Date.now()
    if (at - turned < resolutionMs / 2) return
    turned = at
    now = at
    for (const hear of hearers) hear()
  }
  return {
    subscribe: (hear) => {
      hearers.add(hear)
      if (stop === null) {
        turned = Date.now()
        stop = whileSeen(turn, resolutionMs)
      }
      return () => {
        hearers.delete(hear)
        if (hearers.size > 0) return
        stop?.()
        stop = null
      }
    },
    read: () => now,
  }
}

const still: Clock = { subscribe: () => () => {}, read: () => 0 }

const clocks = new Map<number, Clock>()

const clockOf = (resolutionMs: number | null): Clock => {
  if (resolutionMs === null) return still
  const clock = clocks.get(resolutionMs) ?? createClock(resolutionMs)
  clocks.set(resolutionMs, clock)
  return clock
}

/** The current time, refreshed every `resolutionMs`: `RELATIVE_TICK_MS` for a time in words, a second only for one that counts up; `null` reads it once and never re-renders. */
export const useNow = (resolutionMs: number | null): number => {
  const [held, setHeld] = useState(() => ({ at: Date.now(), resolutionMs }))
  const since = held.resolutionMs === resolutionMs ? held : { at: Date.now(), resolutionMs }
  if (since !== held) setHeld(since)
  const clock = clockOf(resolutionMs)
  return Math.max(since.at, useSyncExternalStore(clock.subscribe, clock.read, clock.read))
}
