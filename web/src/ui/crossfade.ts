import { prefersReducedMotion } from '../lib/motion'
import { cutTo, dismiss, enter, haunt, isGhost, paneOf, shownBy, vanish } from './ghost'
import { glideAll, placeOf, stepsOf, type Spot } from './glide'

/** How far content moves toward its place, in pixels. */
export const SHIFT = 10

/** Which way a change goes along an order: 1 forward, -1 back, 0 when the two have no order. */
export const wayOf = (from: string, to: string, order: readonly string[] | undefined): number => {
  const a = order?.indexOf(from) ?? -1
  const b = order?.indexOf(to) ?? -1
  return a < 0 || b < 0 ? 0 : Math.sign(b - a)
}

type Place = {
  parent: HTMLElement
  spot: Spot
  box: DOMRect
  opacity: number
  top: number
  left: number
}

/** What a region showed just before a change, and where each part of it stood. */
export type Held = { region: HTMLElement; places: Map<HTMLElement, Place> }

const DEEP = 6
const WIDE = 400
const PARTS = 8
const LEAST = { width: 160, height: 56 }

/** Containers whose children are rows or marks, which move by themselves. */
const LISTS = new Set([
  'TABLE',
  'TBODY',
  'THEAD',
  'TR',
  'UL',
  'OL',
  'DL',
  'SELECT',
  'P',
  'PRE',
  'BUTTON',
  'A',
  'LABEL',
])

const coming = new WeakMap<HTMLElement, Animation>()

const partsOf = (parent: HTMLElement): HTMLElement[] =>
  Array.from(parent.children).filter((n): n is HTMLElement => n instanceof HTMLElement && !isGhost(n))

/** A place inside a region, whatever happens to the region itself. */
const spotIn = (region: HTMLElement): ((el: HTMLElement) => Spot) => {
  const at = placeOf(region)
  return (el) => {
    const { x, y } = placeOf(el)
    return { x: x - at.x, y: y - at.y }
  }
}

const walk = (region: HTMLElement): Map<HTMLElement, Place> => {
  const places = new Map<HTMLElement, Place>()
  const spotOf = spotIn(region)
  let level = [region]
  for (let depth = 0; depth < DEEP && level.length > 0; depth += 1) {
    const next: HTMLElement[] = []
    for (const parent of level) {
      const parts = partsOf(parent)
      if (places.size + parts.length > WIDE) continue
      for (const el of parts) {
        places.set(el, {
          parent,
          spot: spotOf(el),
          box: el.getBoundingClientRect(),
          opacity: shownBy(el, coming.get(el)),
          top: el.scrollTop,
          left: el.scrollLeft,
        })
        if (!LISTS.has(el.tagName)) next.push(el)
      }
    }
    level = next
  }
  return places
}

/** Remembers a region before React changes it; null when nothing may move or the page itself is fading over. */
export const hold = (region: HTMLElement | null): Held | null => {
  dismiss()
  if (!region || prefersReducedMotion() || document.documentElement.hasAttribute('data-vt')) return null
  return { region, places: walk(region) }
}

const taken = new WeakSet<HTMLElement>()

type Swapped = { parent: HTMLElement; gone: HTMLElement[]; came: HTMLElement[] }

const large = (b: DOMRect): boolean => b.width >= LEAST.width && b.height >= LEAST.height

/** Whether a box holds other content now, not the same long list with a few rows more or fewer. */
export const isSwap = (stayed: number, gone: number, came: number): boolean =>
  gone + came > 0 && (stayed <= 1 || gone + came <= PARTS)

const swappedIn = ({ places }: Held): Swapped[] => {
  const by = new Map<HTMLElement, HTMLElement[]>()
  for (const [el, { parent }] of places) {
    if (!parent.isConnected) continue
    const gone = by.get(parent) ?? []
    if (el.parentNode === null && !taken.has(el)) gone.push(el)
    by.set(parent, gone)
  }
  return Array.from(by, ([parent, gone]) => {
    const now = partsOf(parent)
    return { parent, gone, came: now.filter((n) => !places.has(n)), stayed: now.filter((n) => places.has(n)) }
  }).filter(
    ({ parent, gone, came, stayed }) =>
      isSwap(stayed.length, gone.length, came.length) &&
      !LISTS.has(parent.tagName) &&
      !parent.closest('.swap') &&
      (gone.some((el) => large(places.get(el)!.box)) || came.some((el) => large(el.getBoundingClientRect()))),
  )
}

type Out = { el: HTMLElement; place: Place; at: DOMRect }

const boxesOf = (parent: HTMLElement): string =>
  partsOf(parent)
    .map((n) => `${n.offsetTop},${n.offsetLeft},${n.offsetWidth},${n.offsetHeight}`)
    .join()

/** Shows removed nodes again where they stood, out of the flow; gives none back when that would move anything that stays. */
const raise = ({ parent, gone }: Swapped, held: Held): Out[] => {
  const before = boxesOf(parent)
  const pane = paneOf(parent)
  const shown = gone.flatMap((el) => {
    const place = held.places.get(el)!
    const cut = cutTo(place.box, pane)
    if (cut === null || !haunt(el)) return []
    Object.assign(el.style, {
      position: 'absolute',
      insetBlock: '0 auto',
      insetInline: '0 auto',
      margin: '0',
      inlineSize: `${place.box.width}px`,
      blockSize: `${place.box.height}px`,
      maxInlineSize: 'none',
      minBlockSize: '0',
      clipPath: cut,
    })
    parent.append(el)
    return [{ el, place }]
  })
  if (boxesOf(parent) !== before) {
    for (const { el } of shown) el.remove()
    return []
  }
  for (const { el, place } of shown)
    if (place.top !== 0 || place.left !== 0)
      el.scrollTo({ top: place.top, left: place.left, behavior: 'instant' })
  return shown.map(({ el, place }) => ({ el, place, at: el.getBoundingClientRect() }))
}

const glideRest = ({ region, places }: Held): void => {
  const spotOf = spotIn(region)
  const was = new Map(Array.from(places, ([el, p]) => [el, p.spot]))
  const now = new Map(Array.from(was.keys(), (el) => [el, el.isConnected ? spotOf(el) : null]))
  const here = new Map(Array.from(now).filter((e): e is [HTMLElement, Spot] => e[1] !== null))
  glideAll(stepsOf(partsOf(region), partsOf, was, here), innerHeight)
}

/** Fades what a region lost over what it got in its place, old and new at once, the new moving in from the side the reader went to; what stays glides to its new place. */
export const carry = (held: Held, way: number): void => {
  glideRest(held)
  for (const swap of swappedIn(held)) {
    for (const el of swap.gone) taken.add(el)
    for (const el of swap.came) if (!coming.has(el)) coming.set(el, enter(el, way * SHIFT))
    for (const { el, place, at } of raise(swap, held))
      vanish(
        el,
        { x: place.box.left - at.left, y: place.box.top - at.top, opacity: place.opacity },
        -way * SHIFT,
      )
  }
}

type Waiting = { el: HTMLElement; parent: HTMLElement; before: Element | null; after: Element | null }

let waiting: Waiting[] = []

const replace = (): void => {
  const all = waiting.filter((w) => !w.el.isConnected && w.parent.isConnected)
  waiting = []
  if (all.length === 0 || prefersReducedMotion() || document.documentElement.hasAttribute('data-vt')) return
  for (const { el, parent, before, after } of all) {
    const came: HTMLElement[] = []
    const first = before?.isConnected ? before.nextElementSibling : parent.firstElementChild
    for (let n = first; n && n !== after; n = n.nextElementSibling)
      if (n instanceof HTMLElement && !isGhost(n)) came.push(n)
    if (came.length === 0 || came.length > PARTS || !haunt(el)) continue
    const size = parent.getBoundingClientRect()
    const box = came[0]!.getBoundingClientRect()
    el.style.cssText = `position: absolute; margin: 0; inline-size: ${box.width}px; max-block-size: ${size.height}px; overflow: clip`
    const boxes = boxesOf(parent)
    came[0]!.before(el)
    if (boxesOf(parent) === boxes) vanish(el)
    else el.remove()
    for (const n of came) if (n.getAnimations().length === 0) coming.set(n, enter(n, 0))
  }
}

/** A ref for a placeholder: when React puts the content in its place, the placeholder fades out over it instead of going at once. */
export const placeholder = (el: HTMLElement | null): (() => void) | undefined => {
  if (!el) return undefined
  return () => {
    const parent = el.parentElement
    if (!parent) return
    if (waiting.length === 0) queueMicrotask(replace)
    waiting.push({ el, parent, before: el.previousElementSibling, after: el.nextElementSibling })
  }
}
