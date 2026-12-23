/** Calls `read` at once, then every `ms` while the tab is on screen, and at once when the tab comes back; what it returns stops it. */
export const whileSeen = (read: () => void, ms: number): (() => void) => {
  const look = (): void => {
    if (!document.hidden) read()
  }
  look()
  const timer = setInterval(look, ms)
  document.addEventListener('visibilitychange', look)
  return () => {
    clearInterval(timer)
    document.removeEventListener('visibilitychange', look)
  }
}
