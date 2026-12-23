import { clamp } from '../../../lib/stats'

export type Spot = { x: number; y: number }

/** What a surface does with a drag, a pinch or a wheel; `scroll` answers whether it took a plain wheel. */
export type Hands = {
  pan: (dx: number, dy: number) => void
  zoom: (factor: number, at: Spot) => void
  scroll: (dx: number, dy: number) => boolean
  moving: (on: boolean) => void
}

const DRAG_FROM = 4

const REST_MS = 160

const LINE = 16

const NOTCH = 25

/** The scale of one wheel or pinch event: about 1.28 for a notch of a mouse wheel, small for a trackpad. */
export const wheelFactor = (delta: number): number => Math.exp(-clamp(delta, -NOTCH, NOTCH) / 100)

const middleOf = (spots: readonly Spot[]): Spot => ({
  x: spots.reduce((n, s) => n + s.x, 0) / Math.max(1, spots.length),
  y: spots.reduce((n, s) => n + s.y, 0) / Math.max(1, spots.length),
})

const spreadOf = (spots: readonly Spot[]): number => {
  const [a, b] = spots
  return a && b ? Math.hypot(a.x - b.x, a.y - b.y) : 0
}

/** What hands are listened to on: an element, as far as this needs one. */
export type Surface = Pick<
  HTMLElement,
  'addEventListener' | 'removeEventListener' | 'dataset' | 'isConnected' | 'setPointerCapture'
> & { getBoundingClientRect: () => { left: number; top: number } }

/** Listens to drag, pinch and wheel on a surface; a press that moved never counts as a click. Returns how to stop. */
export const listenHands = (host: Surface, hands: Hands): (() => void) => {
  const down = new Map<number, Spot>()
  let from: Spot | null = null
  let dragging = false
  let dragged = false
  let rest: ReturnType<typeof setTimeout> | undefined

  const inside = (at: Spot): Spot => {
    const r = host.getBoundingClientRect()
    return { x: at.x - r.left, y: at.y - r.top }
  }
  const stir = (): void => {
    clearTimeout(rest)
    hands.moving(true)
    rest = setTimeout(() => hands.moving(false), REST_MS)
  }

  const onWheel = (e: WheelEvent): void => {
    const unit = e.deltaMode === 1 ? LINE : 1
    if (e.ctrlKey || e.metaKey) {
      e.preventDefault()
      stir()
      hands.zoom(wheelFactor(e.deltaY * unit), inside({ x: e.clientX, y: e.clientY }))
      return
    }
    if (!hands.scroll(e.deltaX * unit, e.deltaY * unit)) return
    e.preventDefault()
    stir()
  }

  const onDown = (e: PointerEvent): void => {
    if (e.pointerType === 'mouse' && e.button !== 0) return
    if (down.size === 0) dragged = false
    down.set(e.pointerId, { x: e.clientX, y: e.clientY })
    from = middleOf([...down.values()])
  }
  const onMove = (e: PointerEvent): void => {
    if (!from || !down.has(e.pointerId)) return
    if (e.buttons === 0) {
      onUp(e)
      return
    }
    const spread = spreadOf([...down.values()])
    down.set(e.pointerId, { x: e.clientX, y: e.clientY })
    const spots = [...down.values()]
    const at = middleOf(spots)
    if (!dragging) {
      if (spots.length < 2 && Math.hypot(at.x - from.x, at.y - from.y) < DRAG_FROM) return
      dragging = true
      dragged = true
      host.dataset.dragging = ''
      for (const id of down.keys()) if (host.isConnected) host.setPointerCapture(id)
    }
    stir()
    if (spots.length > 1 && spread > 0) hands.zoom(spreadOf(spots) / spread, inside(at))
    hands.pan(at.x - from.x, at.y - from.y)
    from = at
  }
  const onUp = (e: PointerEvent): void => {
    down.delete(e.pointerId)
    from = down.size > 0 ? middleOf([...down.values()]) : null
    if (down.size > 0) return
    dragging = false
    delete host.dataset.dragging
  }
  const onClick = (e: MouseEvent): void => {
    if (!dragged) return
    dragged = false
    e.preventDefault()
    e.stopPropagation()
  }

  host.addEventListener('wheel', onWheel, { passive: false })
  host.addEventListener('pointerdown', onDown)
  host.addEventListener('pointermove', onMove)
  host.addEventListener('pointerup', onUp)
  host.addEventListener('pointercancel', onUp)
  host.addEventListener('click', onClick, true)
  return () => {
    clearTimeout(rest)
    host.removeEventListener('wheel', onWheel)
    host.removeEventListener('pointerdown', onDown)
    host.removeEventListener('pointermove', onMove)
    host.removeEventListener('pointerup', onUp)
    host.removeEventListener('pointercancel', onUp)
    host.removeEventListener('click', onClick, true)
  }
}

const typing = (target: EventTarget | null): boolean =>
  target instanceof HTMLElement &&
  (target.isContentEditable ||
    target instanceof HTMLTextAreaElement ||
    target instanceof HTMLSelectElement ||
    (target instanceof HTMLInputElement && !['checkbox', 'radio', 'range', 'button'].includes(target.type)))

export type ZoomKeys = { zoom: (direction: 1 | -1) => void; fit: () => void; blocked: () => boolean }

/** The keys `+`, `-` and `0` for the picture on the page, wherever the focus is except in a field. */
export const listenZoomKeys = ({ zoom, fit, blocked }: ZoomKeys): (() => void) => {
  const onKey = (e: KeyboardEvent): void => {
    if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || typing(e.target) || blocked()) return
    if (e.key === '+' || e.key === '=') zoom(1)
    else if (e.key === '-' || e.key === '_') zoom(-1)
    else if (e.key === '0') fit()
    else return
    e.preventDefault()
  }
  addEventListener('keydown', onKey)
  return () => removeEventListener('keydown', onKey)
}
