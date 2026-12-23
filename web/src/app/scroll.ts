import { onPlace, pathOf, place, queryOf } from './address'
import { createPanelScroll } from './panelScroll'

type Entry = { id: string; y: number }

const CAP_MS = 5000
const MAX_ENTRIES = 200
const CONTENT = 'content'
const FLOOR = 'content-floor'

/** What identifies the page a place shows: its path, its tab and the replay that takes its place, never a selection inside the tab, such as the test open beside its list. */
export const scrollIdentity = (to: string): string => {
  const path = pathOf(to)
  const query = queryOf(to)
  const tab = query.get('tab')
  const test = tab === 'tests' && query.has('replay') ? query.get('test') : null
  return tab ? `${path}?tab=${tab}${test ? `&test=${test}&replay` : ''}` : path
}

/** Remembers the scroll position of every history entry and says where a visit to one should land. */
export const createScrollBook = () => {
  const entries = new Map<string, Entry>()
  let current = ''
  return {
    /** Whether a visit to an entry is a way back or forward: to another one than the entry on screen, and one that was on screen before. */
    knows: (key: string): boolean => key !== current && entries.has(key),
    record(y: number): void {
      const entry = entries.get(current)
      if (entry) entry.y = y
    },
    visit(key: string, id: string, y: number): number | null {
      const known = key === current ? undefined : entries.get(key)
      const stays = entries.get(current)?.id === id
      const land = known?.id === id ? known.y : stays ? null : 0
      entries.set(key, { id, y: land ?? y })
      if (entries.size > MAX_ENTRIES) {
        const oldest = entries.keys().next()
        if (!oldest.done) entries.delete(oldest.value)
      }
      current = key
      return land
    },
  }
}

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null

const uniqueKey = (): string => `${Date.now().toString(36)}${Math.random().toString(36).slice(2)}`

/** Names the entry of the history that is open now: it is the same again when back or forward return to it. */
export const entryKey = (): string => {
  const state: unknown = history.state
  if (record(state) && typeof state.scrollKey === 'string') return state.scrollKey
  const scrollKey = uniqueKey()
  history.replaceState({ ...(record(state) ? state : {}), scrollKey }, '')
  return scrollKey
}

const idle = (): void => {}

const content = (): HTMLElement | null => document.getElementById(CONTENT)

/** Holds the page at least as long as the reader has scrolled, so it cannot lose its scroll while a part of it is swapped. */
const setFloor = (box: HTMLElement | null): void => {
  const floor = document.getElementById(FLOOR)
  if (floor) floor.style.insetBlockStart = box ? `${box.scrollTop + box.clientHeight - 1}px` : ''
}

let shown = idle
let panelsShown = idle
let returned = false

/** Whether the reader came to the place on screen by back or forward, where every panel stands as it was left. */
export const cameBack = (): boolean => returned

/** Tells the scroll that the page on screen now draws the address in the bar. */
export const pageShown = (): void => {
  shown()
  panelsShown()
}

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

/** Gives each page and each of its panels its own scroll: a new page opens at the top, back and forward return to where it was left, and a part swapped inside a page leaves the reader in place. A page that stood at the top and opens at the top costs nothing.
 * Call it before anything that draws on an address change. */
export const restoreScroll = (): (() => void) => {
  const book = createScrollBook()
  const panels = createPanelScroll((change) => {
    const box = content()
    return box ? watchContent(box)(change) : idle
  })
  let restoring = false
  let stop = idle

  const rest = (): void => {
    restoring = false
    stop = idle
    shown = idle
    setFloor(null)
  }

  const follow = (box: HTMLElement, y: number): void => {
    const interrupts = ['wheel', 'touchstart', 'keydown', 'pointerdown'] as const
    const interrupt = (): void => stop()
    for (const t of interrupts) box.addEventListener(t, interrupt, { passive: true })
    stop = followOffset(box, y, watchContent(box), () => {
      for (const t of interrupts) box.removeEventListener(t, interrupt)
      rest()
      book.record(box.scrollTop)
    })
  }

  const land = (y: number | null): void => {
    const box = content()
    const at = y ?? box?.scrollTop ?? 0
    rest()
    if (!box) return
    if (y === null && box.scrollHeight - box.clientHeight >= at) {
      book.record(at)
      return
    }
    restoring = true
    follow(box, at)
  }

  const onMove = (): void => {
    const box = content()
    const top = box?.scrollTop ?? 0
    if (box && !restoring) book.record(top)
    stop()
    const [key, id] = [entryKey(), scrollIdentity(place())]
    returned = book.knows(key)
    panels.move(key, id)
    const y = book.visit(key, id, top)
    if (!box || (top === 0 && (y ?? 0) === 0)) return
    restoring = true
    if (y === null) setFloor(box)
    const late = setTimeout(() => land(y), CAP_MS)
    shown = () => {
      clearTimeout(late)
      land(y)
    }
    stop = () => {
      clearTimeout(late)
      rest()
    }
  }

  const onAct = (): void => {
    const box = content()
    if (!box || restoring || box.scrollTop === 0) return
    setFloor(box)
    requestAnimationFrame(() => {
      if (!restoring) setFloor(null)
    })
  }

  const onScroll = (e: Event): void => {
    const box = content()
    if (!restoring && box && e.target === box) book.record(box.scrollTop)
    else if (e.target !== box && e.target instanceof Element && box?.contains(e.target))
      panels.scrolled(e.target)
  }

  const acts = ['click', 'keydown'] as const
  document.addEventListener('scroll', onScroll, { capture: true, passive: true })
  for (const t of acts) document.addEventListener(t, onAct, { capture: true, passive: true })
  const unhear = onPlace(onMove)
  panelsShown = panels.shown
  onMove()
  return () => {
    stop()
    panels.stop()
    panelsShown = idle
    unhear()
    document.removeEventListener('scroll', onScroll, { capture: true })
    for (const t of acts) document.removeEventListener(t, onAct, { capture: true })
  }
}
