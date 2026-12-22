import { EASE, MOTION } from '../lib/motion'

/** A distance, in pixels. */
export type Spot = { x: number; y: number }

/** How far a movement that still runs holds an element from its place. */
export const midway = (el: HTMLElement): Spot => {
  const { transform } = getComputedStyle(el)
  if (transform === 'none') return { x: 0, y: 0 }
  const m = new DOMMatrixReadOnly(transform)
  return { x: m.m41, y: m.m42 }
}

/** Lets an element glide to its place from `x`, `y` pixels beside it; `reach` is the farthest it may start. */
export const glide = (el: HTMLElement, { x, y }: Spot, reach = Number.POSITIVE_INFINITY): Animation => {
  const k = Math.min(1, reach / Math.max(Math.abs(x), Math.abs(y), 1))
  return el.animate([{ transform: `translate(${x * k}px, ${y * k}px)` }, { transform: 'none' }], {
    duration: MOTION.settle,
    easing: EASE.settle,
  })
}

const scrolls = (el: Element): boolean => /auto|scroll/.test(getComputedStyle(el).overflowY)

/** Lets what stands under a block glide to its new place after the block grew by `by` pixels, or shrank when it is negative; only what is on screen moves. */
export const glideUnder = (block: HTMLElement, by: number): void => {
  if (by === 0) return
  const edge = block.getBoundingClientRect().bottom - 1
  const moved: HTMLElement[] = []
  for (let n: HTMLElement | null = block; n && n !== document.body && !scrolls(n); n = n.parentElement)
    for (let s = n.nextElementSibling; s; s = s.nextElementSibling) {
      const { top } = s.getBoundingClientRect()
      if (Math.min(top, top - by) > innerHeight) break
      if (s instanceof HTMLElement && top >= edge) moved.push(s)
    }
  for (const el of moved) glide(el, { x: 0, y: -by }, innerHeight)
}
