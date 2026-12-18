import { useEffect, useEffectEvent, useRef, useState, useSyncExternalStore, type PointerEvent } from 'react'
import { fitTransform, panBy, zoomAt, type Bounds, type Size, type Transform } from './viewport'

const NARROW = '(max-width: 48rem)'

const subscribeNarrow = (cb: () => void) => {
  const mq = matchMedia(NARROW)
  mq.addEventListener('change', cb)
  return () => mq.removeEventListener('change', cb)
}

export const useNarrow = (): boolean =>
  useSyncExternalStore(subscribeNarrow, () => matchMedia(NARROW).matches)

type Point = { x: number; y: number }

const interactive = (target: EventTarget): boolean =>
  target instanceof Element && target.closest('[data-cv-node], [data-cv-ui]') !== null

const distance = (a: Point, b: Point): number => Math.hypot(a.x - b.x, a.y - b.y)

export const useViewport = (bounds: Bounds) => {
  const [el, setEl] = useState<HTMLDivElement | null>(null)
  const pointers = useRef(new Map<number, Point>())
  const [size, setSize] = useState<Size>({ w: 0, h: 0 })
  const [manual, setManual] = useState<Transform | null>(null)
  const [dragging, setDragging] = useState(false)
  const t = manual ?? fitTransform(bounds, size)

  const update = (fn: (t: Transform) => Transform) =>
    setManual((prev) => fn(prev ?? fitTransform(bounds, size)))

  useEffect(() => {
    if (!el) return undefined
    const ro = new ResizeObserver(([entry]) => {
      if (entry) setSize({ w: entry.contentRect.width, h: entry.contentRect.height })
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [el])

  const zoom = useEffectEvent((e: WheelEvent, target: HTMLElement) => {
    e.preventDefault()
    const r = target.getBoundingClientRect()
    const factor = Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0015))
    update((cur) => zoomAt(cur, factor, e.clientX - r.left, e.clientY - r.top))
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

  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (interactive(e.target)) return
    e.currentTarget.setPointerCapture(e.pointerId)
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    setDragging(true)
  }

  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const prev = pointers.current.get(e.pointerId)
    if (!prev) return
    const next = { x: e.clientX, y: e.clientY }
    const others = [...pointers.current.entries()].filter(([id]) => id !== e.pointerId).map(([, p]) => p)
    const other = others[0]
    pointers.current.set(e.pointerId, next)
    if (other) {
      const r = e.currentTarget.getBoundingClientRect()
      const before = distance(prev, other)
      const after = distance(next, other)
      if (before > 0 && after > 0)
        update((cur) =>
          zoomAt(cur, after / before, (next.x + other.x) / 2 - r.left, (next.y + other.y) / 2 - r.top),
        )
      return
    }
    update((cur) => panBy(cur, next.x - prev.x, next.y - prev.y))
  }

  const onPointerUp = (e: PointerEvent<HTMLDivElement>) => {
    pointers.current.delete(e.pointerId)
    if (pointers.current.size === 0) setDragging(false)
  }

  return {
    el,
    ref: setEl,
    size,
    t,
    dragging,
    update,
    fit: () => setManual(null),
    handlers: { onPointerDown, onPointerMove, onPointerUp, onPointerCancel: onPointerUp },
  }
}
