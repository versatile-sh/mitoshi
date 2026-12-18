type Entry = { id: string; y: number }

const FRAMES = 90
const CONTENT = 'content'

/** What identifies the page a hash shows: its path and its tab, never a selection inside the tab. */
export const scrollIdentity = (hash: string): string => {
  const raw = hash.replace(/^#\/?/, '')
  const at = raw.indexOf('?')
  const path = at === -1 ? raw : raw.slice(0, at)
  const tab = new URLSearchParams(at === -1 ? '' : raw.slice(at + 1)).get('tab')
  return tab ? `${path}?tab=${tab}` : path
}

/** Remembers the scroll position of every history entry and says where a visit to one should land. */
export const createScrollBook = () => {
  const entries = new Map<string, Entry>()
  let current = ''
  return {
    record(y: number): void {
      const entry = entries.get(current)
      if (entry) entry.y = y
    },
    visit(key: string, id: string, y: number): number | null {
      const known = entries.get(key)
      if (known) {
        current = key
        return known.y
      }
      const left = entries.get(current)
      const same = left?.id === id
      entries.set(key, { id, y: same ? y : 0 })
      current = key
      return same ? null : 0
    },
  }
}

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null

const uniqueKey = (): string => `${Date.now().toString(36)}${Math.random().toString(36).slice(2)}`

const entryKey = (): string => {
  const state: unknown = history.state
  if (record(state) && typeof state.scrollKey === 'string') return state.scrollKey
  const scrollKey = uniqueKey()
  history.replaceState({ ...(record(state) ? state : {}), scrollKey }, '')
  return scrollKey
}

const idle = (): void => {}

const content = (): HTMLElement | null => document.getElementById(CONTENT)

/** Gives each page its own scroll: a new page opens at the top, back and forward return to where the page was left. */
export const restoreScroll = (): (() => void) => {
  const book = createScrollBook()
  let restoring = false
  let stop = idle

  const place = (y: number): void => {
    const box = content()
    if (!box) return
    if (y === 0) {
      box.scrollTo({ top: 0, behavior: 'instant' })
      return
    }
    let frame = 0
    let left = FRAMES
    const interrupts = ['wheel', 'touchstart', 'keydown', 'pointerdown'] as const
    restoring = true
    stop = () => {
      cancelAnimationFrame(frame)
      for (const t of interrupts) box.removeEventListener(t, stop)
      restoring = false
      book.record(box.scrollTop)
      stop = idle
    }
    for (const t of interrupts) box.addEventListener(t, stop, { passive: true })
    const step = (): void => {
      const max = box.scrollHeight - box.clientHeight
      box.scrollTo({ top: Math.min(y, max), behavior: 'instant' })
      left -= 1
      if (max >= y || left <= 0) stop()
      else frame = requestAnimationFrame(step)
    }
    step()
  }

  const onHashChange = (): void => {
    stop()
    const target = book.visit(entryKey(), scrollIdentity(location.hash), content()?.scrollTop ?? 0)
    if (target !== null) place(target)
  }

  const onScroll = (e: Event): void => {
    const box = content()
    if (!restoring && box && e.target === box) book.record(box.scrollTop)
  }

  document.addEventListener('scroll', onScroll, { capture: true, passive: true })
  addEventListener('hashchange', onHashChange)
  onHashChange()
  return () => {
    stop()
    document.removeEventListener('scroll', onScroll, { capture: true })
    removeEventListener('hashchange', onHashChange)
  }
}
