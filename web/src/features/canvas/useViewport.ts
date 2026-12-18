import {
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
} from 'react'
import { createViewportStore, type ViewportStore, type ViewState } from './viewportStore'
import { panBy, zoomAt, zoomTo, ZOOM_STEP, type Bounds, type Transform } from './viewport'

const NARROW = '(max-width: 48rem)'
const DRAG_PX = 4

const subscribeNarrow = (cb: () => void) => {
  const mq = matchMedia(NARROW)
  mq.addEventListener('change', cb)
  return () => mq.removeEventListener('change', cb)
}

export const useNarrow = (): boolean =>
  useSyncExternalStore(subscribeNarrow, () => matchMedia(NARROW).matches)

export const useViewState = (store: ViewportStore): ViewState =>
  useSyncExternalStore(store.subscribe, store.snapshot)

export const useZoomPercent = (store: ViewportStore): number =>
  useSyncExternalStore(store.subscribe, () => Math.round(store.snapshot().t.k * 100))

export const useMoving = (store: ViewportStore): boolean =>
  useSyncExternalStore(store.subscribe, () => store.snapshot().moving)

type Point = { x: number; y: number }

const distance = (a: Point, b: Point): number => Math.hypot(a.x - b.x, a.y - b.y)

const closest = (target: EventTarget, selector: string): boolean =>
  target instanceof Element && target.closest(selector) !== null

export const useViewport = (bounds: Bounds) => {
  const [store] = useState(createViewportStore)
  const [el, setEl] = useState<HTMLDivElement | null>(null)
  const pointers = useRef(new Map<number, Point>())
  const press = useRef<(Point & { id: number }) | null>(null)
  const panning = useRef(false)
  const panned = useRef(false)
  const space = useRef(false)
  const { width, height } = bounds

  useEffect(() => {
    store.setBounds({ width, height })
  }, [store, width, height])

  useEffect(() => () => store.dispose(), [store])

  useEffect(() => {
    if (!el) return undefined
    const ro = new ResizeObserver(([entry]) => {
      if (entry) store.setSize({ w: entry.contentRect.width, h: entry.contentRect.height })
    })
    ro.observe(el)
    store.setSize({ w: el.clientWidth, h: el.clientHeight })
    return () => ro.disconnect()
  }, [el, store])

  useEffect(() => {
    if (!el) return undefined
    const release = () => {
      space.current = false
      delete el.dataset['space']
    }
    addEventListener('blur', release)
    return () => removeEventListener('blur', release)
  }, [el])

  const zoom = useEffectEvent((e: WheelEvent, target: HTMLElement) => {
    e.preventDefault()
    const r = target.getBoundingClientRect()
    const factor = Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0015))
    store.update((cur) => zoomAt(cur, factor, e.clientX - r.left, e.clientY - r.top))
  })
  useEffect(
    function syncWheelZoom() {
      if (!el) return undefined
      const wheel = (e: WheelEvent) => zoom(e, el)
      el.addEventListener('wheel', wheel, { passive: false })
      return () => el.removeEventListener('wheel', wheel)
    },
    [el],
  )

  const begin = (e: PointerEvent<HTMLDivElement>) => {
    e.currentTarget.setPointerCapture(e.pointerId)
    press.current = null
    panning.current = true
    e.currentTarget.dataset['dragging'] = ''
  }

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 && e.button !== 1) return
    if (closest(e.target, '[data-cv-ui]')) return
    const onNode = closest(e.target, '[data-cv-node]')
    panned.current = false
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    if (!onNode) e.currentTarget.focus({ preventScroll: true })
    if (!onNode || space.current || e.button === 1) begin(e)
    else press.current = { id: e.pointerId, x: e.clientX, y: e.clientY }
  }

  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const prev = pointers.current.get(e.pointerId)
    if (!prev) return
    const next = { x: e.clientX, y: e.clientY }
    const pending = press.current
    if (pending && pending.id === e.pointerId) {
      if (distance(pending, next) < DRAG_PX) return
      begin(e)
    }
    if (!panning.current) return
    const others = [...pointers.current.entries()].filter(([id]) => id !== e.pointerId).map(([, p]) => p)
    const other = others[0]
    pointers.current.set(e.pointerId, next)
    panned.current = true
    if (other) {
      const r = e.currentTarget.getBoundingClientRect()
      const before = distance(prev, other)
      const after = distance(next, other)
      if (before > 0 && after > 0)
        store.update((cur) =>
          zoomAt(cur, after / before, (next.x + other.x) / 2 - r.left, (next.y + other.y) / 2 - r.top),
        )
      return
    }
    store.update((cur) => panBy(cur, next.x - prev.x, next.y - prev.y))
  }

  const onPointerUp = (e: PointerEvent<HTMLDivElement>) => {
    pointers.current.delete(e.pointerId)
    if (press.current?.id === e.pointerId) press.current = null
    if (pointers.current.size > 0) return
    panning.current = false
    delete e.currentTarget.dataset['dragging']
    if (panned.current) setTimeout(() => (panned.current = false), 0)
  }

  const onClickCapture = (e: MouseEvent<HTMLDivElement>) => {
    if (!panned.current) return
    e.stopPropagation()
    e.preventDefault()
  }

  const onSpaceDown = (e: KeyboardEvent<HTMLDivElement>): boolean => {
    if (e.key !== ' ' || closest(e.target, '[data-cv-ui]')) return false
    space.current = true
    e.currentTarget.dataset['space'] = ''
    e.preventDefault()
    return true
  }

  const onKeyUp = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== ' ' || closest(e.target, '[data-cv-ui]')) return
    space.current = false
    delete e.currentTarget.dataset['space']
    e.preventDefault()
  }

  const zoomBy = (factor: number) => {
    const s = store.size()
    store.update((cur) => zoomAt(cur, factor, s.w / 2, s.h / 2), true)
  }

  const zoomOne = () => {
    const s = store.size()
    store.update((cur) => zoomTo(cur, 1, s.w / 2, s.h / 2), true)
  }

  const apply = (fn: (t: Transform) => Transform, glide = true) => store.update(fn, glide)

  return {
    store,
    el,
    ref: setEl,
    attachWorld: store.attach,
    apply,
    zoomIn: () => zoomBy(ZOOM_STEP),
    zoomOut: () => zoomBy(1 / ZOOM_STEP),
    zoomOne,
    fit: store.fit,
    onSpaceDown,
    handlers: {
      onPointerDown,
      onPointerMove,
      onPointerUp,
      onPointerCancel: onPointerUp,
      onClickCapture,
      onKeyUp,
    },
  }
}

export type Viewport = ReturnType<typeof useViewport>
