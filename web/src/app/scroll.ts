type Entry = { id: string; y: number }

const CAP_MS = 5000
const MAX_ENTRIES = 200
const CONTENT = 'content'

/** What identifies the page a hash shows: its path, its tab and the test opened in place of the tab, never a selection inside the tab. */
export const scrollIdentity = (hash: string): string => {
  const raw = hash.replace(/^#\/?/, '')
  const at = raw.indexOf('?')
  const path = at === -1 ? raw : raw.slice(0, at)
  const query = new URLSearchParams(at === -1 ? '' : raw.slice(at + 1))
  const tab = query.get('tab')
  const test = tab === 'tests' ? query.get('test') : null
  return tab ? `${path}?tab=${tab}${test ? `&test=${test}` : ''}` : path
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
      if (entries.size > MAX_ENTRIES) {
        const oldest = entries.keys().next()
        if (!oldest.done) entries.delete(oldest.value)
      }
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

type Scroller = {
  scrollHeight: number
  clientHeight: number
  scrollTo: (options: ScrollToOptions) => void
}

/** Scrolls toward `y` each time the content changes, until it fits or the cap passes; returns a stop function. */
export const followOffset = (
  box: Scroller,
  y: number,
  watch: (change: () => void) => () => void,
  done: () => void,
  capMs = CAP_MS,
): (() => void) => {
  let over = false
  let unwatch = idle
  const finish = (): void => {
    if (over) return
    over = true
    unwatch()
    clearTimeout(timer)
    done()
  }
  const attempt = (): void => {
    if (over) return
    const max = box.scrollHeight - box.clientHeight
    box.scrollTo({ top: Math.min(y, max), behavior: 'instant' })
    if (max >= y) finish()
  }
  const timer = setTimeout(finish, capMs)
  unwatch = watch(attempt)
  attempt()
  return finish
}

const watchContent =
  (box: HTMLElement) =>
  (change: () => void): (() => void) => {
    const sizes = new ResizeObserver(change)
    const seen = new Set<Element>()
    const track = (): void => {
      for (const child of box.children)
        if (!seen.has(child)) {
          seen.add(child)
          sizes.observe(child)
        }
    }
    const tree = new MutationObserver(() => {
      track()
      change()
    })
    track()
    sizes.observe(box)
    tree.observe(box, { childList: true, subtree: true })
    return () => {
      sizes.disconnect()
      tree.disconnect()
    }
  }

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
    const interrupts = ['wheel', 'touchstart', 'keydown', 'pointerdown'] as const
    const interrupt = (): void => stop()
    restoring = true
    for (const t of interrupts) box.addEventListener(t, interrupt, { passive: true })
    const end = followOffset(box, y, watchContent(box), () => {
      for (const t of interrupts) box.removeEventListener(t, interrupt)
      restoring = false
      book.record(box.scrollTop)
      stop = idle
    })
    if (restoring) stop = end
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
