import { useSyncExternalStore } from 'react'

let now = Date.now()
const listeners = new Set<() => void>()
let timer: ReturnType<typeof setInterval> | null = null

const subscribe = (cb: () => void) => {
  listeners.add(cb)
  timer ??= setInterval(() => {
    if (document.hidden) return
    now = Date.now()
    for (const l of listeners) l()
  }, 1000)
  return () => {
    listeners.delete(cb)
    if (listeners.size === 0 && timer) {
      clearInterval(timer)
      timer = null
    }
  }
}

export const useNow = (): number => useSyncExternalStore(subscribe, () => now)
