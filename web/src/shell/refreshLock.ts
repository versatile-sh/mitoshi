/** Longest a click refresh may show as busy, whatever the network does. */
export const REFRESH_CAP_MS = 8000

/** Shortest busy time, so a cached refresh still shows one full turn of the icon. */
export const REFRESH_MIN_MS = 900

const POLL_MS = 100

type Clock = { now: () => number; sleep: (ms: number) => Promise<void> }

const realClock: Clock = {
  now: () => performance.now(),
  sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
}

/** Resolves once none of the queries pending just after the click is still pending, never before `REFRESH_MIN_MS` and never after `REFRESH_CAP_MS`. */
export const settle = async (pending: () => ReadonlySet<string>, clock: Clock = realClock): Promise<void> => {
  const start = clock.now()
  await clock.sleep(POLL_MS)
  const started = pending()
  const step = async (): Promise<void> => {
    const elapsed = clock.now() - start
    if (elapsed >= REFRESH_CAP_MS) return
    const now = pending()
    const open = [...started].some((key) => now.has(key))
    if (!open && elapsed >= REFRESH_MIN_MS) return
    await clock.sleep(POLL_MS)
    return step()
  }
  return step()
}

type Listener = () => void

/** One refresh at a time for the whole app: a second click while one is settling is ignored. */
export const createRefreshLock = () => {
  let busy = false
  const listeners = new Set<Listener>()
  const emit = () => listeners.forEach((l) => l())
  return {
    isBusy: () => busy,
    subscribe: (l: Listener) => {
      listeners.add(l)
      return () => {
        listeners.delete(l)
      }
    },
    run: (start: () => void, done: () => Promise<void>): boolean => {
      if (busy) return false
      busy = true
      emit()
      start()
      void done().finally(() => {
        busy = false
        emit()
      })
      return true
    },
  }
}

export const refreshLock = createRefreshLock()
