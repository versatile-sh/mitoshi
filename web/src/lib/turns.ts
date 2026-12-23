import { whenIdle } from './idle'

type Soon = (run: () => void) => () => void

/** Waits until the browser has nothing else to do, but no longer than this; the answer cancels it. */
export const idleWithin =
  (ms: number): Soon =>
  (run) =>
    whenIdle(run, ms)

/** Waits this long and then for `soon`; the answer cancels it. */
export const afterPause =
  (ms: number, soon: Soon = whenIdle): Soon =>
  (run) => {
    let stop = (): void => window.clearTimeout(id)
    const id = window.setTimeout(() => {
      stop = soon(run)
    }, ms)
    return () => stop()
  }

type Turns = { soon?: Soon; first?: Soon; atOnce?: number }

/** Gives pieces of work their turn, `atOnce` of them each time `soon` says so, by default when the browser has nothing else to do; the answer of a turn gives it back. The first ones after nobody waited come when `first` says so, which can take longer: what is given back before then costs nothing. */
export const createTurns = ({ soon = whenIdle, first = soon, atOnce = 1 }: Turns = {}): Soon => {
  const waiting = new Set<() => void>()
  let stop: (() => void) | null = null
  const next = (): void => {
    stop = null
    for (const run of [...waiting].slice(0, atOnce)) if (waiting.delete(run)) run()
    if (waiting.size > 0) stop ??= soon(next)
  }
  return (run) => {
    waiting.add(run)
    stop ??= first(next)
    return () => {
      waiting.delete(run)
      if (waiting.size > 0) return
      stop?.()
      stop = null
    }
  }
}
