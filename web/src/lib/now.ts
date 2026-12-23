import { useState, useSyncExternalStore } from 'react'
import { whileSeen } from './whileSeen'

type Clock = { subscribe: (hear: () => void) => () => void; read: () => number }

let behind = 0

/** The time of the page: that of the machine, or what `startTimeAt` made of it. Whatever is shown or compared with data reads this one. */
export const pageTime = (): number => Date.now() - behind

/** An instant of the machine's clock, such as when an answer came in, in the time of the page. */
export const onPage = (at: number): number => at - behind

/** Lets the time of the page begin at an instant and go on from there, as sample data needs it; `null` gives it back to the machine. */
export const startTimeAt = (iso: string | null): void => {
  behind = iso === null ? 0 : Date.now() - Date.parse(iso)
}

/** The tick for a reader of `relative()`, whose finest unit is a minute: a faster tick only re-renders what did not change. */
export const RELATIVE_TICK_MS = 60_000

/** One timer for everybody who follows the time at the same pace. `read` is its last turn, so a new reader draws nothing again. */
export const createClock = (resolutionMs: number): Clock => {
  const hearers = new Set<() => void>()
  let now = 0
  let turned = 0
  let stop: (() => void) | null = null
  const turn = (): void => {
    const at = pageTime()
    if (at - turned < resolutionMs / 2) return
    turned = at
    now = at
    for (const hear of hearers) hear()
  }
  return {
    subscribe: (hear) => {
      hearers.add(hear)
      if (stop === null) {
        turned = pageTime()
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
  const [held, setHeld] = useState(() => ({ at: pageTime(), resolutionMs }))
  const since = held.resolutionMs === resolutionMs ? held : { at: pageTime(), resolutionMs }
  if (since !== held) setHeld(since)
  const clock = clockOf(resolutionMs)
  return Math.max(since.at, useSyncExternalStore(clock.subscribe, clock.read, clock.read))
}
