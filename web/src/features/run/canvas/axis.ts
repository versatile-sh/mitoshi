import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'
import { MOTION, prefersReducedMotion } from '../../../lib/motion'
import { clamp } from '../../../lib/stats'
import { isModalOpen } from '../../../ui'
import { listenHands, listenZoomKeys } from './gestures'
import {
  fitSight,
  heldSight,
  pivotOf,
  sightOf,
  slideSight,
  TIME_STEP,
  zoomOfSight,
  zoomSight,
  type Reach,
  type Sight,
  type Stretch,
} from './sight'

/** The part of the axis that is written out: pixels per second, and the seconds between which it has its marks. */
export type Frame = { px: number; from: number; to: number }

/** The time axis of a timeline: it owns what is in sight, outside React, so a gesture only moves what is already drawn. */
export type Axis = {
  percent: ExternalStore<number>
  frame: ExternalStore<Frame>
  room: ExternalStore<number>
  attach: (host: HTMLElement | null) => (() => void) | undefined
  span: (seconds: number) => void
  aim: (at: Stretch | null) => void
  weigh: (starts: readonly number[]) => void
  zoom: (direction: 1 | -1) => void
  fit: () => void
  show: (at: Stretch) => void
}

const STRETCH = { least: 0.7, most: 1.45 }

export const createAxis = (): Axis => {
  const percent = createExternalStore(100)
  const frame = createExternalStore<Frame>({ px: 1, from: 0, to: 0 })
  const room = createExternalStore(0)
  let host: HTMLElement | null = null
  let plot: HTMLElement | null = null
  let moved: HTMLElement[] = []
  let thumb: HTMLElement | null = null
  let reach: Reach = { span: 0, width: 0 }
  let sight: Sight = { from: 0, px: 1 }
  let laid = 1
  let target: Stretch | null = null
  let weights: readonly number[] = []
  let placed = false
  let taken = false
  let gliding: ReturnType<typeof setTimeout> | undefined

  const ready = (): boolean => host !== null && reach.span > 0 && reach.width > 0
  const inSight = (): Stretch => ({ from: sight.from, to: sight.from + reach.width / sight.px })

  const write = (): void => {
    const { from, to } = inSight()
    const f = frame.get()
    if (f.px === laid && f.from <= Math.max(0, from) && f.to >= Math.min(reach.span, to)) return
    const more = to - from
    frame.set({ px: laid, from: Math.max(0, from - more), to: Math.min(reach.span, to + more) })
  }
  const move = (): void => {
    const stretch = sight.px / laid
    const transform = `translateX(${-sight.from * sight.px}px) scaleX(${stretch})`
    for (const el of moved) {
      el.style.transform = transform
      el.style.setProperty('--back', String(1 / stretch))
    }
    const { from, to } = inSight()
    const start = clamp(from / reach.span, 0, 1)
    const share = clamp(to / reach.span, 0, 1) - start
    thumb?.style.setProperty('transform', `translateX(${start * 100}%) scaleX(${share})`)
    host?.toggleAttribute('data-zoomed', taken)
    percent.set(Math.round(zoomOfSight(sight, reach) * 100))
  }
  const lay = (): void => {
    clearTimeout(gliding)
    if (!host) return
    delete host.dataset.glide
    laid = sight.px
    for (const el of moved) el.style.setProperty('--px', `${laid}px`)
    move()
    write()
  }
  const glide = (): void => {
    if (!host || !placed || prefersReducedMotion()) {
      lay()
      return
    }
    clearTimeout(gliding)
    host.dataset.glide = ''
    move()
    gliding = setTimeout(lay, MOTION.morph)
  }
  const follow = (): void => {
    if (host) delete host.dataset.glide
    clearTimeout(gliding)
    const stretch = sight.px / laid
    if (stretch < STRETCH.least || stretch > STRETCH.most) lay()
    else {
      move()
      write()
    }
  }
  const standing = (): Sight => {
    const [first] = moved
    if (!first || host?.dataset.glide === undefined) return sight
    const m = new DOMMatrixReadOnly(getComputedStyle(first).transform)
    const px = laid * m.a
    return { from: -m.e / px, px }
  }

  const fit = (soft: boolean): void => {
    taken = false
    if (!ready()) return
    sight = fitSight(reach)
    if (soft) glide()
    else lay()
    placed = true
  }
  const take = (next: Sight): void => {
    taken = zoomOfSight(next, reach) > 1.001
    sight = next
  }
  const zoom = (direction: 1 | -1): void => {
    if (!ready()) return
    const x = (pivotOf(inSight(), target, weights) - sight.from) * sight.px
    take(zoomSight(sight, x, direction > 0 ? TIME_STEP : 1 / TIME_STEP, reach))
    glide()
  }
  const reached = (next: Reach): void => {
    reach = next
    if (!ready()) return
    if (placed && taken) {
      sight = heldSight(sight, reach)
      lay()
    } else fit(false)
  }
  const measured = (): void => {
    if (!host || !plot) return
    const { clientWidth: width } = plot
    const scrolls = getComputedStyle(host).overflowY !== 'visible'
    room.set(
      scrolls
        ? Math.max(0, host.clientHeight - (plot.parentElement?.offsetHeight ?? 0))
        : Number.POSITIVE_INFINITY,
    )
    if (width !== reach.width) reached({ ...reach, width })
  }
  const slide = (dx: number): void => {
    take(slideSight(standing(), dx, reach))
    follow()
  }

  return {
    percent,
    frame,
    room,
    attach: (el) => {
      if (!el) return undefined
      host = el
      plot = el.querySelector<HTMLElement>('[data-plot]')
      moved = [...el.querySelectorAll<HTMLElement>('[data-moved]')]
      thumb = el.querySelector<HTMLElement>('[data-sight]')
      placed = false
      reach = { ...reach, width: 0 }
      measured()
      const observer = new ResizeObserver(measured)
      observer.observe(el)
      if (plot) observer.observe(plot)
      const stopHands = listenHands(el, {
        pan: (dx, dy) => {
          el.scrollTop -= dy
          if (ready() && dx !== 0) slide(dx)
        },
        zoom: (factor, at) => {
          if (!ready() || !plot) return
          const x = at.x + el.getBoundingClientRect().left - plot.getBoundingClientRect().left
          take(zoomSight(standing(), clamp(x, 0, reach.width), factor, reach))
          follow()
        },
        scroll: (dx, dy) => {
          if (!taken || Math.abs(dx) <= Math.abs(dy)) return false
          slide(-dx)
          return true
        },
        moving: (on) => {
          if (on) el.dataset.moving = ''
          else {
            delete el.dataset.moving
            if (sight.px !== laid && el.dataset.glide === undefined) lay()
          }
        },
      })
      const stopKeys = listenZoomKeys({ zoom, fit: () => fit(true), blocked: isModalOpen })
      return () => {
        clearTimeout(gliding)
        observer.disconnect()
        stopHands()
        stopKeys()
        host = null
        plot = null
        moved = []
        thumb = null
      }
    },
    span: (seconds) => {
      if (seconds !== reach.span) reached({ ...reach, span: seconds })
    },
    aim: (at) => {
      target = at
    },
    weigh: (starts) => {
      weights = starts
    },
    zoom,
    fit: () => fit(true),
    show: (at) => {
      if (!ready() || !taken) return
      const next = sightOf(sight, at.from, at.to, reach)
      if (next === sight) return
      take(next)
      glide()
    },
  }
}
