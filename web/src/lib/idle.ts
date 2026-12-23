import { isRecord } from './record'

/** Whether the reader asked the browser to save data, so that nothing is brought before somebody opens it. */
export const savesData = (): boolean => {
  const line: unknown = 'connection' in navigator ? navigator.connection : null
  return isRecord(line) && line['saveData'] === true
}

/** Runs once when the browser has nothing else to do, at the latest `within` milliseconds from now; the answer cancels it. */
export const whenIdle = (run: () => void, within = 4000): (() => void) => {
  if (typeof window.requestIdleCallback === 'function') {
    const id = window.requestIdleCallback(run, { timeout: within })
    return () => window.cancelIdleCallback(id)
  }
  const id = window.setTimeout(run, Math.min(within, 1500))
  return () => window.clearTimeout(id)
}
