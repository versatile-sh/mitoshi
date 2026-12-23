import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'
import { createGlide } from './glide'
import { isModalOpen } from '../../../ui'
import { createDressing, type Part } from './dressing'
import { listenHands, listenZoomKeys } from './gestures'
import type { GraphEdge } from './graph'
import type { Flow, Layout } from './layout'
import type { Spot } from './moves'
import { chainOf } from './plan'
import { createRooms } from './rooms'
import {
  between,
  dotPatch,
  fitView,
  heldView,
  limitsOf,
  revealView,
  STEP,
  stayView,
  zoomAt,
  type Area,
  type Rect,
  type View,
} from './viewport'
import { chainPath } from './wires'
import { createZooming, type Zooming } from './zooming'

/** What there is to see: where the nodes and the jobs in them stand, and which of them wait for which. */
export type Picture = { layout: Layout; spots: readonly Spot[]; links: readonly GraphEdge[] }

/** The surface the canvas lies on: it owns where the picture stands, outside React, so a gesture draws nothing again. */
export type Stage = {
  zooming: ExternalStore<Zooming>
  /** Which way the run is read, null while the room for it is not known yet. */
  flow: ExternalStore<Flow | null>
  attach: (host: HTMLElement | null) => (() => void) | undefined
  lay: (next: Picture) => void
  /** Leaves this box where it is on the screen when the next picture comes, whatever grows or shrinks with it. */
  keep: (box: string) => void
  /** Lights the box under the pointer or the focus with all that leads to it and follows from it. */
  light: (box: string | null) => void
  /** Brings the picked job in sight when it is picked, and again when the room for the picture changes, until the reader moves the picture. */
  pick: (job: number | null, at: Rect | undefined) => void
  /** Gives the rows that were drawn since the last picture the text and the details of the zoom. */
  dress: () => void
  zoom: (direction: 1 | -1) => void
  fit: () => void
  reveal: (part: Rect) => void
}

const NONE: Area = { width: 0, height: 0 }

const BLANK: Picture = { layout: { boxes: new Map(), wires: [], ...NONE }, spots: [], links: [] }

const NARROW = 832

const rooms = createRooms<Area>()

let lastFlow: Flow | null = null

const partsIn = (world: HTMLElement, { layout, spots }: Picture): Part[] => {
  const jobs = new Map(spots.map((s) => [String(s.job), s] as const))
  return [...world.querySelectorAll<HTMLElement>('[data-box], [data-leg]')].flatMap((el) => {
    const { box, leg } = el.dataset
    const at = box === undefined ? jobs.get(leg ?? '') : layout.boxes.get(box)
    const says = box === undefined ? 'rowDetail' : 'detail'
    return at ? [{ el, says, x: at.x, y: at.y, width: at.width, height: at.height }] : []
  })
}

export const createStage = (): Stage => {
  const { zooming, tell } = createZooming()
  const flow = createExternalStore(lastFlow)
  const dressing = createDressing()
  const glide = createGlide()
  let host: HTMLElement | null = null
  let world: HTMLElement | null = null
  let dots: HTMLElement | null = null
  let veil: HTMLElement | null = null
  let picture = BLANK
  let room = NONE
  let view: View = { x: 0, y: 0, z: 1 }
  let patch: Rect = { x: 0, y: 0, width: 0, height: 0 }
  let gap = 0
  let placed = false
  let moved = false
  let held: number | null = null
  let soft = false
  let wanted: Rect | null = null
  let lit: string | null = null
  let kept: string | null = null
  let shown: number | null = null
  let goal: View | null = null
  let moving = false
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
    const { least, most } = limitsOf(picture.layout, room)
    const { z } = goal ?? view
    return {
      percent: Math.round(z * 100),
      out: z > least * 1.001,
      in: z < most * 0.999,
      next: moved ? 'all' : null,
    }
  }
  const spread = (): void => {
    const next = dotPatch(view, room, patch, gap)
    if (!dots || !veil || next === null) return
    patch = next.rect
    gap = next.gap
    const cover = `translate:${patch.x}px ${patch.y}px;inline-size:${patch.width}px;block-size:${patch.height}px`
    dots.style.cssText = `--dots:${gap}px;${cover}`
    veil.style.cssText = cover
  }
  const dress = (): void => dressing.dress({ view, room, rests: !moving && goal === null })
  const place = (next: View): void => {
    view = next
    if (!host || !world) return
    world.style.transform = `translate(${view.x}px, ${view.y}px) scale(${view.z})`
    dress()
    spread()
    tell(said())
  }
  const stand = (): View => {
    glide.stop()
    goal = null
    return view
  }
  const go = (to: View, slowly: boolean): void => {
    const from = stand()
    if (!slowly || host?.dataset.settled === undefined) {
      place(to)
      return
    }
    goal = to
    glide.run((e) => {
      if (e === 1) goal = null
      place(e === 1 ? to : between(from, to, e))
    })
  }
  const ready = (): boolean => picture.layout.width > 0 && room.width > 0 && room.height > 0
  const fit = (slowly = true): void => {
    if (!ready()) return
    moved = false
    go(fitView(picture.layout, room), slowly)
    placed = true
  }
  const move = (next: View, slowly = false): void => {
    moved = true
    wanted = null
    go(heldView(next, picture.layout, room), slowly)
  }
  const bring = (): void => {
    if (!wanted || !placed || !ready()) return
    const from = goal ?? view
    const next = revealView(from, wanted, room)
    if (next !== from) go(next, true)
  }

  const zoom = (direction: 1 | -1): void => {
    const at = { x: room.width / 2, y: room.height / 2 }
    move(zoomAt(goal ?? view, at, direction > 0 ? STEP : 1 / STEP, limitsOf(picture.layout, room)), true)
  }
  const light = (): void => {
    if (!world) return
    const chain = lit === null ? null : chainOf(picture.links, lit)
    for (const el of world.querySelectorAll<HTMLElement>('[data-box]'))
      el.toggleAttribute('data-lit', chain?.has(el.dataset.box ?? '') === true)
    veil?.toggleAttribute('data-on', chain !== null)
    world
      .querySelector('[data-chain]')
      ?.setAttribute('d', chain ? chainPath(picture.layout.wires, chain) : '')
  }
  const settle = (el: HTMLElement): void => {
    cancelAnimationFrame(painted)
    delete el.dataset.settled
    painted = requestAnimationFrame(() => {
      painted = requestAnimationFrame(() => (el.dataset.settled = ''))
    })
  }
  const stay = (before: Layout): boolean => {
    if (kept === null || !host) return false
    const from = before.boxes.get(kept)
    const to = picture.layout.boxes.get(kept)
    kept = null
    if (!from || !to) return false
    settle(host)
    move(stayView(goal ?? view, from, to))
    return true
  }
  const resized = (): void => {
    const before = room
    const first = !placed
    measure()
    if (first) fit(false)
    else if (before.width === room.width && before.height === room.height) return
    else if (moved || held !== null) {
      dress()
      spread()
    } else fit(soft)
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
      veil = el.querySelector<HTMLElement>('[data-veil]')
      placed = false
      room = rooms.recall(el) ?? NONE
      settle(el)
      const observer = new ResizeObserver(resized)
      observer.observe(el)
      const stopHands = listenHands(el, {
        pan: (dx, dy) => {
          const { x, y, z } = stand()
          move({ x: x + dx, y: y + dy, z })
        },
        zoom: (factor, at) => move(zoomAt(stand(), at, factor, limitsOf(picture.layout, room))),
        scroll: (dx, dy) => {
          const { x, y, z } = stand()
          move({ x: x - dx, y: y - dy, z })
          return true
        },
        moving: (on) => {
          moving = on
          if (!on) dress()
        },
      })
      const stopKeys = listenZoomKeys({ zoom, fit: () => fit(), blocked: isModalOpen })
      return () => {
        stand()
        moving = false
        cancelAnimationFrame(painted)
        delete el.dataset.settled
        dressing.stop()
        observer.disconnect()
        stopHands()
        stopKeys()
        host = null
        world = null
        dots = null
        veil = null
      }
    },
    lay: (next) => {
      const before = picture.layout
      const { width, height } = before
      const grew = width !== next.layout.width || height !== next.layout.height
      picture = next
      if (world) dressing.know(partsIn(world, next))
      if (!(grew && stay(before))) {
        if (!moved && grew) fit()
        else dress()
      }
      if (lit !== null) light()
    },
    keep: (box) => {
      kept = box
    },
    light: (box) => {
      if (box === lit) return
      lit = box
      light()
    },
    pick: (job, at) => {
      if (held !== null && job === null) {
        soft = true
        wanted = null
        shown = null
      }
      held = job
      if (job === null || !at) return
      if (shown !== job) {
        shown = job
        wanted = at
        bring()
      } else if (wanted) wanted = at
    },
    dress: () => {
      if (world) dressing.know(partsIn(world, picture))
      dress()
    },
    zoom,
    fit: () => fit(),
    reveal: (part) => {
      wanted = part
      bring()
    },
  }
}
