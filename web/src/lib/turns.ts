import { whenIdle } from './idle'

type Soon = (run: () => void) => () => void

/** Waits this long and then until the browser has nothing else to do; the answer cancels it. */
export const afterPause =
  (ms: number): Soon =>
  (run) => {
    let stop = (): void => window.clearTimeout(id)
    const id = window.setTimeout(() => {
      stop = whenIdle(run)
    }, ms)
    return () => stop()
  }

/** Gives one piece of work after another its turn, each when the browser has nothing else to do; the answer of a turn gives it back. The first one after nobody waited comes when `first` says so, which can take longer: what is given back before then costs nothing. */
export const createTurns = (soon: Soon = whenIdle, first: Soon = soon): Soon => {
  const waiting = new Set<() => void>()
  let stop: (() => void) | null = null
  const next = (): void => {
    stop = null
    const [run] = waiting
    if (!run) return
    waiting.delete(run)
    run()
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
