import { EASE, MOTION } from '../lib/motion'

/** A place or a distance, in pixels. */
export type Spot = { x: number; y: number }

/** Where an element stands inside `root` by its layout alone: no transform and no scrolling counts. */
export const placeOf = (el: HTMLElement, root?: HTMLElement): Spot => {
  let x = 0
  let y = 0
  for (let n: Element | null = el; n instanceof HTMLElement && n !== root; n = n.offsetParent) {
    x += n.offsetLeft
    y += n.offsetTop
  }
  return { x, y }
}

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

export type Step<T> = Spot & { el: T }

/** The parts that have to move, each by how far it stood from its new place: a part that moved as a whole counts once, and what moved inside it only by the rest. `scrolled` is what the browser scrolled by itself in the same change. */
export const stepsOf = <T>(
  roots: readonly T[],
  partsOf: (el: T) => readonly T[],
  was: ReadonlyMap<T, Spot>,
  now: ReadonlyMap<T, Spot>,
  scrolled = 0,
): Step<T>[] => {
  const steps: Step<T>[] = []
  const visit = (el: T, carried: Spot): void => {
    const a = was.get(el)
    const b = now.get(el)
    if (!b) return
    const x = a ? a.x - b.x - carried.x : 0
    const y = a ? a.y - b.y - carried.y : 0
    const moves = Math.abs(x) >= 1 || Math.abs(y) >= 1
    if (moves) steps.push({ el, x, y })
    const by = moves ? { x: carried.x + x, y: carried.y + y } : carried
    for (const p of partsOf(el)) visit(p, by)
  }
  for (const r of roots) visit(r, { x: 0, y: -scrolled })
  return steps
}

const justMoved = (el: HTMLElement): boolean =>
  el.getAnimations().some((a) => a.pending || a.currentTime === 0)

/** Glides many at once, all from where they are on screen now; one that already started in this frame keeps its own movement. */
export const glideAll = (steps: readonly Step<HTMLElement>[], reach: number): void => {
  const moves = steps
    .filter(({ el }) => !justMoved(el))
    .map(({ el, x, y }) => {
      const m = midway(el)
      return { el, from: { x: x + m.x, y: y + m.y } }
    })
  for (const { el, from } of moves) glide(el, from, reach)
}
