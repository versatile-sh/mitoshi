/** Calls `read` at once and again after as many ms as its answer names, or `usual`, while the tab is on screen, and at once when the tab comes back; what it returns stops it. */
export const paced = (read: () => Promise<number> | void, usual: number): (() => void) => {
  let timer: ReturnType<typeof setTimeout> | undefined
  let reading = false
  let stopped = false
  const look = async (): Promise<void> => {
    if (document.hidden || reading) return
    clearTimeout(timer)
    reading = true
    const next = await Promise.resolve(read()).catch(() => usual)
    reading = false
    if (!stopped) timer = setTimeout(seen, next ?? usual)
  }
  const seen = (): void => void look()
  seen()
  document.addEventListener('visibilitychange', seen)
  return () => {
    stopped = true
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', seen)
  }
}
