import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'

/** How far in the reader is, null while nothing is drawn, and at the start; whether there is more to zoom to on each side, and where the last button goes: to everything, back to the start or nowhere. */
export type Zooming = {
  percent: number | null
  start: number
  out: boolean
  in: boolean
  next: 'all' | 'start' | null
}

const alike = (a: Zooming, b: Zooming): boolean =>
  a.percent === b.percent && a.start === b.start && a.out === b.out && a.in === b.in && a.next === b.next

/** Where a stage says how far in it is; its tools draw again only when one of them looks different. */
export const createZooming = (): { zooming: ExternalStore<Zooming>; tell: (now: Zooming) => void } => {
  const zooming = createExternalStore<Zooming>({
    percent: null,
    start: 100,
    out: true,
    in: true,
    next: 'all',
  })
  return {
    zooming,
    tell: (now) => {
      if (!alike(now, zooming.get())) zooming.set(now)
    },
  }
}
