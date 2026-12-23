import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'
import { MOTION, prefersReducedMotion } from '../../../lib/motion'
import { isModalOpen } from '../../../ui'
import { listenHands, listenZoomKeys } from './gestures'
import type { Flow } from './layout'
import { createRooms } from './rooms'
import {
  detailAt,
  dotPatch,
  fitView,
  heldView,
  limitsOf,
  revealView,
  STEP,
  textScale,
  zoomAt,
  type Area,
  type Rect,
  type View,
} from './viewport'
import { createZooming, type Zooming } from './zooming'

/** The surface the canvas lies on: it owns where the picture stands, outside React, so a gesture draws nothing again. */
export type Stage = {
  zooming: ExternalStore<Zooming>
  flow: ExternalStore<Flow>
  attach: (host: HTMLElement | null) => (() => void) | undefined
  content: (next: Area) => void
  hold: (on: boolean) => void
  zoom: (direction: 1 | -1) => void
  fit: () => void
  reveal: (part: Rect) => void
}

const NONE: Area = { width: 0, height: 0 }

const NARROW = 832

const rooms = createRooms<Area>()

let lastFlow: Flow = 'across'

export const createStage = (): Stage => {
  const { zooming, tell } = createZooming()
  const flow = createExternalStore(lastFlow)
  let host: HTMLElement | null = null
  let world: HTMLElement | null = null
  let dots: HTMLElement | null = null
  let picture = NONE
  let room = NONE
  let view: View = { x: 0, y: 0, z: 1 }
  let patch: Rect = { x: 0, y: 0, width: 0, height: 0 }
  let gap = 0
  let placed = false
  let moved = false
  let held = false
  let soft = false
  let wanted: Rect | null = null
  let text = 0
  let gliding: ReturnType<typeof setTimeout> | undefined
  let painted = 0

  const measure = (): void => {
    if (!host) return
    room = { width: host.clientWidth, height: host.clientHeight }
    const { clientWidth } = host.closest('.panel-frame') ?? host
    if (clientWidth === 0) return
    lastFlow = clientWidth < NARROW ? 'down' : 'across'
    flow.set(lastFlow)
    rooms.keep(host, room)
  }
  const said = (): Zooming => {
    const { least, most } = limitsOf(picture, room)
    return {
      percent: Math.round(view.z * 100),
      out: view.z > least * 1.001,
      in: view.z < most * 0.999,
      next: moved ? 'all' : null,
    }
  }
  const spread = (): void => {
    const next = dotPatch(view, room, patch, gap)
    if (!dots || next === null) return
    patch = next.rect
    gap = next.gap
    dots.style.cssText = `--dots:${gap}px;translate:${patch.x}px ${patch.y}px;inline-size:${patch.width}px;block-size:${patch.height}px`
  }
  const place = (next: View, glide: boolean): void => {
    view = next
    if (!host || !world) return
    clearTimeout(gliding)
    if (glide && !prefersReducedMotion()) {
      host.dataset.glide = ''
      gliding = setTimeout(() => {
        if (host) delete host.dataset.glide
      }, MOTION.morph)
    } else delete host.dataset.glide
    world.style.transform = `translate(${view.x}px, ${view.y}px) scale(${view.z})`
    const scale = textScale(view.z)
    if (scale !== text) {
      text = scale
      world.style.setProperty('--text', scale.toFixed(3))
    }
    host.dataset.detail = detailAt(view.z)
    spread()
    tell(said())
  }
  const standing = (): View => {
    if (!host || !world || host.dataset.glide === undefined) return view
    const m = new DOMMatrixReadOnly(getComputedStyle(world).transform)
    return { x: m.e, y: m.f, z: m.a }
  }
  const ready = (): boolean => picture.width > 0 && room.width > 0 && room.height > 0
  const fit = (glide = true): void => {
    if (!ready()) return
    moved = false
    place(fitView(picture, room), glide && host?.dataset.settled !== undefined)
    placed = true
  }
  const move = (next: View, glide = false): void => {
    moved = true
    wanted = null
    place(heldView(next, picture, room), glide)
  }
  const bring = (): void => {
    if (!wanted || !placed || !ready()) return
    const next = revealView(view, wanted, room)
    if (next !== view) place(next, host?.dataset.settled !== undefined)
  }

  const zoom = (direction: 1 | -1): void => {
    const at = { x: room.width / 2, y: room.height / 2 }
    move(zoomAt(view, at, direction > 0 ? STEP : 1 / STEP, limitsOf(picture, room)), true)
  }
  const resized = (): void => {
    const before = room
    const first = !placed
    measure()
    if (first) fit(false)
    else if (before.width === room.width && before.height === room.height) return
    else if (moved || held) spread()
    else fit(soft)
    soft = false
    bring()
  }

  return {
    zooming,
    flow,
    attach: (el) => {
      if (!el) return undefined
      host = el
      world = el.querySelector<HTMLElement>('[data-world]')
      dots = el.querySelector<HTMLElement>('[data-dots]')
      placed = false
      text = 0
      room = rooms.recall(el) ?? NONE
      painted = requestAnimationFrame(() => {
        painted = requestAnimationFrame(() => (el.dataset.settled = ''))
      })
      const observer = new ResizeObserver(resized)
      observer.observe(el)
      const stopHands = listenHands(el, {
        pan: (dx, dy) => {
          const v = standing()
          move({ x: v.x + dx, y: v.y + dy, z: v.z })
        },
        zoom: (factor, at) => move(zoomAt(standing(), at, factor, limitsOf(picture, room))),
        scroll: (dx, dy) => {
          const v = standing()
          move({ x: v.x - dx, y: v.y - dy, z: v.z })
          return true
        },
        moving: (on) => {
          if (on) el.dataset.moving = ''
          else delete el.dataset.moving
        },
      })
      const stopKeys = listenZoomKeys({ zoom, fit: () => fit(), blocked: isModalOpen })
      return () => {
        clearTimeout(gliding)
        cancelAnimationFrame(painted)
        delete el.dataset.settled
        observer.disconnect()
        stopHands()
        stopKeys()
        host = null
        world = null
        dots = null
      }
    },
    content: (next) => {
      if (next.width === picture.width && next.height === picture.height) return
      picture = next
      if (!moved) fit()
    },
    hold: (on) => {
      if (held && !on) {
        soft = true
        wanted = null
      }
      held = on
    },
    zoom,
    fit: () => fit(),
    reveal: (part) => {
      wanted = part
      bring()
    },
  }
}
