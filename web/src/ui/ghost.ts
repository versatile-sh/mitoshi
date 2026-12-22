import { EASE, MOTION } from '../lib/motion'

/** Past this many elements a copy costs more than the fade is worth, so the old content just goes. */
const MOST = 1500

const HEAVY = 'video, audio, iframe, canvas, object, embed'
const NAMED = ['id', 'name', 'autofocus', 'aria-busy', 'aria-live', 'role']

type Scrolled = { at: number; top: number; left: number }

/** Content on its way out: a node that is no longer part of the page, kept for the eye only. */
export type Ghost = { el: HTMLElement; scrolled: Scrolled[] }

/** The attribute every node that is only there to fade out carries. */
export const GHOST = 'data-ghost'

export const isGhost = (el: Element): boolean => el.hasAttribute(GHOST)

const scrolledIn = (el: HTMLElement): Scrolled[] =>
  Array.from(el.querySelectorAll('*'), (n, at) => ({ at, top: n.scrollTop, left: n.scrollLeft })).filter(
    (s) => s.top !== 0 || s.left !== 0,
  )

/** Takes a node out of reach: no ids, no names, no media, nothing for the pointer, the keyboard or a screen reader. False when it is too large to show again within a frame. */
export const haunt = (el: HTMLElement): boolean => {
  if (el.getElementsByTagName('*').length > MOST) return false
  for (const n of [el, ...el.querySelectorAll(NAMED.map((a) => `[${a}]`).join())])
    for (const a of NAMED) n.removeAttribute(a)
  for (const n of el.querySelectorAll(HEAVY)) n.remove()
  el.setAttribute(GHOST, '')
  el.setAttribute('aria-hidden', 'true')
  el.inert = true
  return true
}

/** Copies an element before it changes; null when it is too large to copy within a frame. */
export const ghostOf = (el: HTMLElement): Ghost | null => {
  if (el.getElementsByTagName('*').length > MOST) return null
  const copy = el.cloneNode(true)
  if (!(copy instanceof HTMLElement)) return null
  const scrolled = scrolledIn(el)
  haunt(copy)
  return { el: copy, scrolled }
}

const leaving = new Set<() => void>()

/** Takes every ghost off the page at once, so the next change starts from a clean one. */
export const dismiss = (): void => {
  for (const drop of leaving) drop()
}

export type From = { x: number; y: number; opacity: number }

const HERE: From = { x: 0, y: 0, opacity: 1 }

/** Fades a ghost out from where it stands, moving it by `x` pixels, in half the time the new content takes to come, and removes it; the result removes it at once. */
export const vanish = (el: HTMLElement, from: From = HERE, x = 0): (() => void) => {
  const at = (dx: number): string => `translate(${from.x + dx}px, ${from.y}px)`
  const gone = el.animate(
    [
      { opacity: from.opacity, transform: at(0) },
      { opacity: 0, transform: at(x) },
    ],
    { duration: MOTION.leave, easing: EASE.settle, fill: 'forwards' },
  )
  const drop = (): void => {
    leaving.delete(drop)
    el.remove()
    gone.cancel()
  }
  leaving.add(drop)
  gone.addEventListener('finish', drop)
  return drop
}

/** Puts a copy into `parent`, scrolled and as visible as its original was, and fades it out. */
export const leave = (ghost: Ghost, parent: HTMLElement, x: number, opacity = 1): (() => void) => {
  parent.append(ghost.el)
  if (ghost.scrolled.length > 0) {
    const nodes = ghost.el.querySelectorAll('*')
    for (const s of ghost.scrolled) nodes[s.at]?.scrollTo({ top: s.top, left: s.left, behavior: 'instant' })
  }
  return vanish(ghost.el, { ...HERE, opacity }, x)
}

/** A part of the screen, in viewport pixels. */
export type Pane = { top: number; left: number; right: number; bottom: number }

/** What a reader can see of the inside of `el`: the screen, cut by every box around it that clips. */
export const paneOf = (el: HTMLElement): Pane => {
  const pane = { top: 0, left: 0, right: innerWidth, bottom: innerHeight }
  for (let n: HTMLElement | null = el; n && n !== document.body; n = n.parentElement) {
    if (getComputedStyle(n).overflowY === 'visible') continue
    const b = n.getBoundingClientRect()
    pane.top = Math.max(pane.top, b.top)
    pane.left = Math.max(pane.left, b.left)
    pane.right = Math.min(pane.right, b.right)
    pane.bottom = Math.min(pane.bottom, b.bottom)
  }
  return pane
}

/** Cuts a box standing at `box` to a pane; empty when it needs no cut, null when nothing of it shows. */
export const cutTo = (box: Pane, pane: Pane): string | null => {
  const t = Math.max(0, pane.top - box.top)
  const r = Math.max(0, box.right - pane.right)
  const b = Math.max(0, box.bottom - pane.bottom)
  const l = Math.max(0, pane.left - box.left)
  if (t + b >= box.bottom - box.top || l + r >= box.right - box.left) return null
  return t + r + b + l === 0 ? '' : `inset(${t}px ${r}px ${b}px ${l}px)`
}

/** Keeps a sideways movement inside `el` from adding a scrollbar; returns what puts the box back as it was. */
export const still = (el: HTMLElement): (() => void) => {
  for (let n: HTMLElement | null = el; n; n = n.parentElement) {
    const { overflowX } = getComputedStyle(n)
    if (overflowX === 'visible') continue
    const box = n
    if (overflowX !== 'auto' || box.scrollWidth > box.clientWidth) break
    box.style.overflowX = 'hidden'
    return () => box.style.removeProperty('overflow-x')
  }
  return () => undefined
}

/** How visible an element is while `come` still fades it in. */
export const shownBy = (el: HTMLElement, come: Animation | null | undefined): number =>
  come?.playState === 'running' ? Number(getComputedStyle(el).opacity) : 1

/** Fades content in from `x` pixels to the side; it is there, readable and clickable, from the first frame. */
export const enter = (el: HTMLElement, x: number): Animation => {
  const release = x === 0 ? () => undefined : still(el.parentElement ?? el)
  const come = el.animate(
    [
      { opacity: 0, transform: x === 0 ? 'none' : `translateX(${x}px)` },
      { opacity: 1, transform: 'none' },
    ],
    { duration: MOTION.settle, easing: EASE.settle },
  )
  come.addEventListener('finish', release)
  come.addEventListener('cancel', release)
  return come
}
