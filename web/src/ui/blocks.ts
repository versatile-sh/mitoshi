import { prefersReducedMotion } from '../lib/motion'
import { regionOf } from './Carry'
import { carry, hold, type Held } from './crossfade'
import { isGhost } from './ghost'
import { glide, glideAll, midway, placeOf, stepsOf, type Spot } from './glide'

/** Where the blocks of a page stood, and the window and the box they stood in. */
type Plan = { width: number; top: number; window: number; spots: Map<HTMLElement, Spot> }

const DEEP = 4
const WIDE = 200

/** Boxes that place their own children: past them the parts are rows, marks or text. */
const CLOSED = '.cell, .stat, table, ul, ol, svg, header, .swap, .collapse'

const parts = (el: Element): HTMLElement[] =>
  Array.from(el.children).filter((n): n is HTMLElement => n instanceof HTMLElement && !isGhost(n))

/** The boxes around an element, up to the page: what stands beside them moves when a click on the element opens, closes or filters something. */
const pathTo = (el: Element, page: HTMLElement): HTMLElement[] => {
  const path: HTMLElement[] = []
  for (let n = el.parentElement; n && n !== page; n = n.parentElement) {
    if (n.matches('table')) path.length = 0
    path.push(n)
  }
  return path
}

const planOf = (page: HTMLElement, scroller: HTMLElement, path: readonly HTMLElement[]): Plan => {
  const spots = new Map<HTMLElement, Spot>()
  const plan = { width: page.offsetWidth, top: placeOf(scroller).y, window: innerHeight, spots }
  let level = [page]
  for (let depth = 0; depth < DEEP && level.length > 0; depth += 1) {
    const next: HTMLElement[] = []
    for (const parent of level)
      for (const el of parts(parent)) {
        if (spots.size >= WIDE) return plan
        spots.set(el, placeOf(el, scroller))
        if (!el.matches(CLOSED)) next.push(el)
      }
    level = next
  }
  for (const box of path) for (const el of parts(box)) spots.set(el, placeOf(el, scroller))
  return plan
}

const ACTS = ['pointerdown', 'keydown', 'click', 'input', 'change'] as const

/** The acts that change a page at once; the others only remember where it stood. */
const CHANGES = new Set<string>(['click', 'input', 'change'])

const ANY = { subtree: true, childList: true, attributes: true, characterData: true }

/** How long a page may still be putting itself together after it opened; until then its blocks just take their place. */
const QUIET = 700

/** Follows what a reader does to a page: what a click or a key swaps fades over, and the blocks glide when one above them grows or shrinks, instead of jumping. Returns a stop function. */
export const watchBlocks = (scroller: HTMLElement): (() => void) => {
  if (typeof ResizeObserver === 'undefined') return () => undefined
  let page: HTMLElement | null = null
  let since = 0
  let plan: Plan | null = null
  let path: readonly HTMLElement[] = []
  let scroll = scroller.scrollTop
  let seen = new WeakSet<HTMLElement>()
  let frame = 0
  let held: Held[] = []
  const measure = (): void => {
    plan = page ? planOf(page, scroller, path) : null
  }
  const sizes = new ResizeObserver(() => settle())
  const follow = (): void => {
    const next = scroller.querySelector<HTMLElement>(':scope > main, :scope > .page')
    if (next !== page) {
      page = next
      since = performance.now()
      seen = new WeakSet()
      sizes.disconnect()
      sizes.observe(scroller)
    }
    for (const el of page ? [page, ...parts(page)] : []) {
      if (seen.has(el)) continue
      seen.add(el)
      sizes.observe(el)
    }
  }
  const settle = (asked = false): void => {
    const before = plan
    follow()
    if (!page) return
    measure()
    if (!before || !plan || before.width !== plan.width || before.window !== plan.window) return
    if ((!asked && performance.now() - since < QUIET) || prefersReducedMotion()) return
    if (document.documentElement.hasAttribute('data-vt')) return
    if (before.top !== plan.top) glide(scroller, { x: 0, y: before.top - plan.top + midway(scroller).y })
    const scrolled = scroller.scrollTop - scroll
    glideAll(stepsOf(parts(page), parts, before.spots, plan.spots, scrolled), scroller.clientHeight)
  }
  const land = (): void => {
    for (const h of held) carry(h, 0)
    settle(true)
    changes.takeRecords()
  }
  const changes = new MutationObserver(() => queueMicrotask(land))
  const onAct = (e: Event): void => {
    const target = e.target instanceof Element ? e.target : null
    if (!target || frame !== 0) return
    follow()
    path = page?.contains(target) ? pathTo(target, page) : []
    measure()
    if (!CHANGES.has(e.type)) return
    held = Array.from(new Set([regionOf(target), scroller]), hold).filter((h) => h !== null)
    if (held.length === 0) return
    for (const { region } of held) changes.observe(region, ANY)
    frame = requestAnimationFrame(() => {
      land()
      changes.disconnect()
      held = []
      frame = 0
    })
  }
  const onScroll = (): void => {
    scroll = scroller.scrollTop
  }
  const tree = new MutationObserver(follow)
  tree.observe(scroller, { childList: true })
  const above = scroller.previousElementSibling
  const notices = new MutationObserver((all) => {
    if (all.some((m) => m.type === 'attributes' || m.target === above)) settle(frame !== 0)
  })
  if (above) notices.observe(above, { ...ANY, characterData: false, attributeFilter: ['data-open'] })
  for (const t of ACTS) document.addEventListener(t, onAct, { capture: true, passive: true })
  scroller.addEventListener('scroll', onScroll, { passive: true })
  follow()
  return () => {
    sizes.disconnect()
    tree.disconnect()
    notices.disconnect()
    changes.disconnect()
    cancelAnimationFrame(frame)
    for (const t of ACTS) document.removeEventListener(t, onAct, { capture: true })
    scroller.removeEventListener('scroll', onScroll)
  }
}
