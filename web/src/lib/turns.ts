import { whenIdle } from './idle'

type Soon = (run: () => void) => () => void

/** Gives one piece of work after another its turn, each when the browser has nothing else to do. What `soon` waits for can be set for a test; the answer of a turn gives it back. */
export const createTurns = (soon: Soon = whenIdle): Soon => {
  const waiting = new Set<() => void>()
  let stop: (() => void) | null = null
  const next = (): void => {
    stop = null
    const [run] = waiting
    if (!run) return
    waiting.delete(run)
    run()
    ask()
  }
  const ask = (): void => {
    if (waiting.size > 0) stop ??= soon(next)
  }
  return (run) => {
    waiting.add(run)
    ask()
    return () => {
      waiting.delete(run)
      if (waiting.size > 0) return
      stop?.()
      stop = null
    }
  }
}
