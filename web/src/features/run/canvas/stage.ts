import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'
import { isModalOpen } from '../../../ui'
import { createDressing, type Part } from './dressing'
import { createFraming, type Left, type Reading, type Step } from './framing'
import { listenHands, listenZoomKeys } from './gestures'
import { createGlide } from './glide'
import type { GraphEdge } from './graph'
import type { Flow, Layout } from './layout'
import { createLeftViews, pictureOf } from './leftViews'
import type { Spot } from './moves'
import { chainOf } from './plan'
import { createRooms } from './rooms'
import { between, dotPatch, flowIn, STEP, type Area, type Rect, type View } from './viewport'
import { chainPath } from './wires'
import { createZooming, type Zooming } from './zooming'

/** What there is to see: where the nodes and the jobs in them stand, which of them wait for which, how to read it at the start, and how much room it takes each way. */
export type Picture = {
  layout: Layout
  spots: readonly Spot[]
  links: readonly GraphEdge[]
  reading: Reading
  ways: (flow: Flow) => Area
}

/** The surface the canvas lies on: it moves the picture outside React, so a gesture draws nothing again. */
export type Stage = {
  zooming: ExternalStore<Zooming>
  /** Which way the run is read, null while the room for it is not known yet. It is settled for the first picture and for each new size of the frame, never by a report of a run that goes on. */
  flow: ExternalStore<Flow | null>
  attach: (host: HTMLElement | null) => (() => void) | undefined
  lay: (next: Picture) => void
  /** Leaves this box where it is on the screen when the next picture comes, whatever grows or shrinks with it. */
  keep: (box: string) => void
  /** Lights the box under the pointer or the focus with all that leads to it and follows from it. */
  light: (box: string | null) => void
  /** Brings the picked job in sight when it is picked, and again when the room for the picture changes, until the reader moves the picture. */
  pick: (job: number | null, at: Spot | undefined) => void
  /** Gives the rows that were drawn since the last picture the text and the details of the zoom. */
  dress: () => void
  zoom: (direction: 1 | -1) => void
  fit: () => void
  reveal: (part: Rect) => void
}

const NONE: Area = { width: 0, height: 0 }

const BLANK: Picture = {
  layout: { boxes: new Map(), wires: [], ...NONE },
  spots: [],
  links: [],
  reading: { least: 0, first: undefined, kind: '' },
  ways: () => NONE,
}

/** The stage itself, and all that there is for it while no panel stands beside it. */
type Rooms = { room: Area; frame: Area }

const rooms = createRooms<Rooms>()

const leftViews = createLeftViews<Left>()

const partsIn = (world: HTMLElement, { layout, spots }: Picture): Part[] => {
  const jobs = new Map(spots.map((s) => [String(s.job), s] as const))
  return [...world.querySelectorAll<HTMLElement>('[data-box], [data-leg]')].flatMap((el) => {
    const { box, leg } = el.dataset
    const at = box === undefined ? jobs.get(leg ?? '') : layout.boxes.get(box)
    const says = box === undefined ? 'rowDetail' : 'detail'
    return at ? [{ el, says, x: at.x, y: at.y, width: at.width, height: at.height }] : []
  })
}

const measure = (el: HTMLElement): Rooms => {
  const room = { width: el.clientWidth, height: el.clientHeight }
  const { clientWidth } = el.closest('.panel-frame') ?? el
  const both = { room, frame: { width: clientWidth, height: room.height } }
  if (clientWidth > 0) rooms.keep(el, both)
  return both
}

export const createStage = (): Stage => {
  const { zooming, tell } = createZooming()
  const flow = createExternalStore<Flow | null>(null)
  const dressing = createDressing()
  const framing = createFraming()
  const glide = createGlide()
  let host: HTMLElement | null = null
  let world: HTMLElement | null = null
  let dots: HTMLElement | null = null
  let veil: HTMLElement | null = null
  let picture = BLANK
  let frame = NONE
  let drawn: View = framing.view()
  let patch: Rect = { x: 0, y: 0, width: 0, height: 0 }
  let gap = 0
  let lit: string | null = null
  let gliding = false
  let moving = false
  let painted = 0

  const turn = (): void => {
    if (frame.width > 0 && picture.reading.first !== undefined)
      flow.set(flowIn(frame, picture.reading.least, picture.ways))
  }
  const said = (): Zooming => {
    const { least, most } = framing.limits()
    const { z } = framing.view()
    return {
      percent: Math.round(z * 100),
      start: Math.round(framing.start() * 100),
      out: z > least * 1.001,
      in: z < most * 0.999,
      next: framing.next(),
    }
  }
  const spread = (): void => {
    const next = dotPatch(drawn, framing.room(), patch, gap)
    if (!dots || !veil || next === null) return
    patch = next.rect
    gap = next.gap
    const cover = `translate:${patch.x}px ${patch.y}px;inline-size:${patch.width}px;block-size:${patch.height}px`
    dots.style.cssText = `--dots:${gap}px;${cover}`
    veil.style.cssText = cover
  }
  const dress = (): void => dressing.dress({ view: drawn, room: framing.room(), rests: !moving && !gliding })
  const place = (next: View): void => {
    drawn = next
    if (!host || !world) return
    world.style.transform = `translate(${drawn.x}px, ${drawn.y}px) scale(${drawn.z})`
    dress()
    spread()
    tell(said())
  }
  const settle = (el: HTMLElement): void => {
    cancelAnimationFrame(painted)
    delete el.dataset.settled
    painted = requestAnimationFrame(() => {
      painted = requestAnimationFrame(() => (el.dataset.settled = ''))
    })
  }
  const go = (step: Step | null): void => {
    if (step === null) return
    const from = drawn
    const { to, way } = step
    glide.stop()
    gliding = false
    if (host && way === 'cut') settle(host)
    if (way !== 'glide' || host?.dataset.settled === undefined) {
      place(to)
      return
    }
    gliding = true
    glide.run((share) => {
      gliding = share < 1
      place(gliding ? between(from, to, share) : to)
    })
  }
  const halt = (): void => {
    glide.stop()
    gliding = false
    framing.halt(drawn)
  }
  const zoom = (direction: 1 | -1): void => go(framing.zoom(direction > 0 ? STEP : 1 / STEP))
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
  const resized = (): void => {
    if (!host) return
    const before = frame
    const now = measure(host)
    frame = now.frame
    if (before.width !== frame.width || before.height !== frame.height) turn()
    go(framing.resize(now.room))
    dress()
    spread()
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
      const known = rooms.recall(el)
      frame = known?.frame ?? NONE
      const run = pictureOf(el)
      framing.enter(known?.room ?? NONE, leftViews.recall(run))
      const stopViews = leftViews.watch(run, framing.left)
      settle(el)
      const observer = new ResizeObserver(resized)
      observer.observe(el)
      const stopHands = listenHands(el, {
        pan: (dx, dy) => {
          halt()
          go(framing.pan(dx, dy))
        },
        zoom: (factor, at) => {
          halt()
          go(framing.zoom(factor, at))
        },
        scroll: (dx, dy) => {
          halt()
          go(framing.pan(-dx, -dy))
          return true
        },
        moving: (on) => {
          moving = on
          if (!on) dress()
        },
      })
      const stopKeys = listenZoomKeys({ zoom, fit: () => go(framing.fit()), blocked: isModalOpen })
      return () => {
        halt()
        moving = false
        cancelAnimationFrame(painted)
        delete el.dataset.settled
        dressing.stop()
        observer.disconnect()
        stopViews()
        stopHands()
        stopKeys()
        host = null
        world = null
        dots = null
        veil = null
      }
    },
    lay: (next) => {
      const isOther = next.reading.kind !== picture.reading.kind
      picture = next
      if (isOther || flow.get() === null) turn()
      if (world) dressing.know(partsIn(world, next))
      go(framing.lay(next.layout, next.reading))
      dress()
      if (lit !== null) light()
    },
    keep: framing.keep,
    light: (box) => {
      if (box === lit) return
      lit = box
      light()
    },
    pick: (job, at) => go(framing.pick(job, at)),
    dress: () => {
      if (world) dressing.know(partsIn(world, picture))
      dress()
    },
    zoom,
    fit: () => go(framing.fit()),
    reveal: (part) => go(framing.reveal(part)),
  }
}
