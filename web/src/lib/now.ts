import { useState, useSyncExternalStore } from 'react'

type Clock = {
  now: number
  listeners: Set<() => void>
  timer: ReturnType<typeof setInterval> | null
  subscribe: (cb: () => void) => () => void
  snapshot: () => number
}

/** The tick for a reader of `relative()`, whose finest unit is a minute: a faster tick only re-renders what did not change. */
export const RELATIVE_TICK_MS = 60_000

const clocks = new Map<number, Clock>()

const clockOf = (resolutionMs: number): Clock => {
  const found = clocks.get(resolutionMs)
  if (found) return found
  const clock: Clock = {
    now: Date.now(),
    listeners: new Set(),
    timer: null,
    subscribe: (cb) => {
      clock.now = Date.now()
      clock.listeners.add(cb)
      clock.timer ??= setInterval(() => {
        if (document.hidden) return
        clock.now = Date.now()
        for (const l of clock.listeners) l()
      }, resolutionMs)
      return () => {
        clock.listeners.delete(cb)
        if (clock.listeners.size === 0 && clock.timer) {
          clearInterval(clock.timer)
          clock.timer = null
        }
      }
    },
    snapshot: () => clock.now,
  }
  clocks.set(resolutionMs, clock)
  return clock
}

const idle = (): (() => void) => () => {}

/** The current time, refreshed every `resolutionMs`: `RELATIVE_TICK_MS` for a time in words, a second only for one that counts up; `null` reads it once and never re-renders. */
export const useNow = (resolutionMs: number | null): number => {
  const [once] = useState(Date.now)
  const clock = clockOf(resolutionMs ?? 1000)
  const tick = useSyncExternalStore(
    resolutionMs === null ? idle : clock.subscribe,
    clock.snapshot,
    clock.snapshot,
  )
  return resolutionMs === null ? once : tick
}
