type Places = ReadonlyMap<string, number>
type Entry = { id: string; places: Map<string, number> }

const CAP_MS = 5000
const MAX_ENTRIES = 200
const CONTENT = 'content'
const NAMED = '[id]:not([id*="_r_"])'
const ACTS = ['wheel', 'touchstart', 'keydown', 'pointerdown'] as const

const idle = (): void => {}

/** Remembers how far the panels of every history entry were scrolled, and says where they stood when the reader returns to one. */
export const createPanelBook = () => {
  const entries = new Map<string, Entry>()
  let current = ''
  return {
    record(name: string, y: number): void {
      const places = entries.get(current)?.places
      if (y > 0) places?.set(name, y)
      else places?.delete(name)
    },
    /** The places of the page that a visit opens, or null while the same page stays on screen. */
    visit(key: string, id: string): Places | null {
      const before = entries.get(current)
      const known = entries.get(key)
      const stays = before?.id === id
      const places = new Map(stays ? before.places : known?.id === id ? known.places : [])
      entries.delete(key)
      entries.set(key, { id, places })
      if (entries.size > MAX_ENTRIES) {
        const oldest = entries.keys().next()
        if (!oldest.done) entries.delete(oldest.value)
      }
      current = key
      return stays ? null : places
    },
  }
}

const panelOf = (name: string): Element | null => {
  const [id = '', own = ''] = name.split(' ')
  const host = document.getElementById(id)
  if (!host || own === '' || host.classList.contains(own)) return host
  return host.getElementsByClassName(own).item(0)
}

/** What finds a scrolled panel again on the next visit: the nearest id of its own and its first class. */
const nameOf = (panel: Element): string | null => {
  const id = panel.closest(NAMED)?.id
  if (id === undefined || id === CONTENT) return null
  const name = `${id} ${panel.classList.item(0) ?? ''}`.trim()
  return panelOf(name) === panel ? name : null
}

type Box = Pick<Element, 'scrollHeight' | 'clientHeight' | 'scrollTo'>

/** Puts every panel back to its place that is on the page and long enough by now; returns the places still to reach. */
export const putBack = (places: Places, find: (name: string) => Box | null): Map<string, number> => {
  const left = new Map(places)
  for (const [name, y] of places) {
    const panel = find(name)
    if (!panel) continue
    const end = panel.scrollHeight - panel.clientHeight
    if (end > 0) panel.scrollTo({ top: Math.min(y, end), behavior: 'instant' })
    if (end >= y) left.delete(name)
  }
  return left
}

type Watch = (change: () => void) => () => void

/** The scroll of the panels of a page: back and forward return to where each one was left, a new page is left alone. */
export const createPanelScroll = (watch: Watch) => {
  const book = createPanelBook()
  const seen = new Map<string, Element>()
  let left: Places = new Map()
  let stop = idle

  const arrive = (): void => {
    const attempt = (): void => {
      left = putBack(left, panelOf)
      if (left.size === 0) stop()
    }
    const unwatch = watch(attempt)
    const over = (): void => stop()
    const timer = setTimeout(over, CAP_MS)
    for (const act of ACTS) document.addEventListener(act, over, { capture: true, passive: true })
    stop = () => {
      stop = idle
      left = new Map()
      clearTimeout(timer)
      unwatch()
      for (const act of ACTS) document.removeEventListener(act, over, { capture: true })
    }
    attempt()
  }

  return {
    scrolled: (panel: Element): void => {
      const name = nameOf(panel)
      if (name === null || left.has(name)) return
      seen.set(name, panel)
      book.record(name, panel.scrollTop)
    },
    move: (key: string, id: string): void => {
      stop()
      for (const [name, panel] of seen) if (panel.isConnected) book.record(name, panel.scrollTop)
      seen.clear()
      left = book.visit(key, id) ?? new Map()
    },
    shown: (): void => {
      if (left.size > 0) arrive()
    },
    stop: (): void => stop(),
  }
}
