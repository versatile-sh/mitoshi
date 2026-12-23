type Ask = (all: boolean) => void
type Scroller = { scrollTop: number; isConnected: boolean }
type Options = { capture?: boolean; passive?: boolean }
type Listen = (type: 'scroll' | 'resize' | 'keydown', heard: (e: Event) => void, how?: Options) => void

/** The window, as far as a long list needs it. */
export type Host = { innerHeight?: number; addEventListener?: Listen; removeEventListener?: Listen }

const idle = (): void => {}

const scrolls = (box: object | null): box is Scroller => box !== null && 'scrollTop' in box

const scrollerOf = (target: object | null): Scroller | null => {
  if (scrolls(target)) return target
  const page = target && 'scrollingElement' in target ? target.scrollingElement : null
  return typeof page === 'object' && scrolls(page) ? page : null
}

const searches = (e: Event & Partial<KeyboardEvent>): boolean =>
  e.key === 'F3' || ((e.ctrlKey || e.metaKey) === true && !e.altKey && e.key?.toLowerCase() === 'f')

/** Tells the long lists of a page when more than their first rows are wanted: once a panel stands scrolled or the window changes its size the next ones, and all of them once the browser searches the page. */
export const createWanted = (host: Host) => {
  const scrolled = new Set<Scroller>()
  const lists = new Set<Ask>()
  let followers = 0
  let height = 0

  const stands = (): boolean => {
    for (const box of scrolled) if (!box.isConnected) scrolled.delete(box)
    return scrolled.size > 0
  }
  const tell = (all: boolean): void => {
    const now = Array.from(lists)
    for (const ask of now) ask(all)
  }
  const onScroll = (e: Event): void => {
    const box = scrollerOf(e.target)
    if (!box) return
    if (box.scrollTop > 0) {
      scrolled.add(box)
      tell(false)
    } else scrolled.delete(box)
  }
  const onResize = (): void => {
    height = 0
    tell(false)
  }
  const onKey = (e: Event): void => {
    if (searches(e)) tell(true)
  }

  return {
    /** How high the window is; read once for each size, because a phone lays the page out to answer. */
    height(): number {
      height ||= host.innerHeight ?? 0
      return height
    },
    /** Listens to the page for as long as a list is on it. */
    follow(): () => void {
      followers += 1
      if (followers === 1) {
        host.addEventListener?.('scroll', onScroll, { capture: true, passive: true })
        host.addEventListener?.('resize', onResize)
        host.addEventListener?.('keydown', onKey, { capture: true })
      }
      return () => {
        followers -= 1
        if (followers > 0) return
        scrolled.clear()
        host.removeEventListener?.('scroll', onScroll, { capture: true })
        host.removeEventListener?.('resize', onResize)
        host.removeEventListener?.('keydown', onKey, { capture: true })
      }
    },
    /** Calls `ask` once more rows are wanted: right away where the page stands scrolled, else at the first sign of it. */
    when(ask: Ask): () => void {
      if (stands()) {
        ask(false)
        return idle
      }
      lists.add(ask)
      return () => void lists.delete(ask)
    },
  }
}
