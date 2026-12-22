import { EASE, MOTION } from '../lib/motion'

/** Past this many elements a row costs more to show again than the fade is worth, so it just goes. */
const MOST = 1500

const HEAVY = 'video, audio, iframe, canvas, object, embed'
const NAMED = ['id', 'name', 'autofocus', 'aria-busy', 'aria-live', 'role']

/** The attribute every node that is only there to fade out carries. */
export const GHOST = 'data-ghost'

export const isGhost = (el: Element): boolean => el.hasAttribute(GHOST)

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

/** Fades a ghost out from `x`, `y` pixels beside where it stands and removes it. */
export const vanish = (el: HTMLElement, { x, y }: { x: number; y: number }): void => {
  const transform = `translate(${x}px, ${y}px)`
  const gone = el.animate(
    [
      { opacity: 1, transform },
      { opacity: 0, transform },
    ],
    { duration: MOTION.leave, easing: EASE.settle, fill: 'forwards' },
  )
  gone.addEventListener('finish', () => {
    el.remove()
    gone.cancel()
  })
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
