import type { Layout, Placed } from './layout'
import type { Spot } from './moves'
import { HEAD } from './node'
import {
  centred,
  fitView,
  heldView,
  isAllSeenAt,
  isSeen,
  limitsOf,
  revealView,
  startView,
  stayView,
  zoomAt,
  type Area,
  type Limits,
  type Rect,
  type View,
} from './viewport'

/** The next place of the picture: there in one movement, there at once, or there at once with every node that moved in it. */
export type Step = { to: View; way: 'glide' | 'now' | 'cut' }

/** What a reader finds when the page opens: the least scale at which the picture can be read, and the box to begin at when not all of it fits at that scale. `kind` says what the picture was drawn from; one of another kind is begun anew, unless the reader moved the one before. */
export type Reading = { least: number; first: string | undefined; kind: string }

/** How the reader left the picture: what it showed, how far the box nearest to the middle of the stage stood from that middle, at which scale, and the job that was brought in sight last. */
export type Left = View & { shows: 'all' | 'part'; box: string; shown: number | null }

/** Decides where the picture of a run stands: all of it in sight, or as much as can be read, until the reader moves it or picks a job. Each thing that happens is answered with the next step, or with null when the picture stays. */
export type Framing = {
  /** Where the picture stands, or where it is on its way to. */
  view: () => View
  room: () => Area
  limits: () => Limits
  /** Where `fit` leads: to all of the picture, back to a start that shows less of it, or nowhere. */
  next: () => 'all' | 'start' | null
  /** The scale of the start. */
  start: () => number
  /** Begins on a stage of this size; the next picture is shown as it was left, or from the start. */
  enter: (room: Area, left?: Left) => void
  /** How the picture stands, once the reader moved it. */
  left: () => Left | undefined
  /** Takes a newer picture. What was clicked, the picked job, or what the reader looks at stays where it is on the screen. */
  lay: (next: Layout, reading?: Reading) => Step | null
  /** Says that this box was clicked to grow or shrink. */
  keep: (box: string) => void
  resize: (room: Area) => Step | null
  /** Brings a job in sight when it is picked, and again when the room changes, until the reader moves the picture. */
  pick: (job: number | null, spot: Spot | undefined) => Step | null
  reveal: (part: Rect) => Step | null
  /** Says where a hand stopped the picture on its way. */
  halt: (at: View) => void
  pan: (dx: number, dy: number) => Step
  /** Scales around a point, or around the middle of the stage. */
  zoom: (factor: number, at?: { x: number; y: number }) => Step
  fit: () => Step | null
}

const NONE: Area = { width: 0, height: 0 }

const BLANK: Layout = { boxes: new Map(), wires: [], ...NONE }

const ANY: Reading = { least: 0, first: undefined, kind: '' }

export const createFraming = (): Framing => {
  let layout = BLANK
  let reading = ANY
  let room = NONE
  let view: View = { x: 0, y: 0, z: 1 }
  let placed = false
  let shows: 'start' | 'all' | 'part' = 'start'
  let picked: { job: number; box: string | undefined } | null = null
  let shown: number | null = null
  let wanted: Rect | null = null
  let kept: string | null = null
  let leaving = false
  let last: Left | undefined
  let entered: Left | undefined

  const ready = (): boolean => layout.width > 0 && room.width > 0 && room.height > 0
  const step = (to: View, way: Step['way']): Step => {
    view = to
    return { to, way }
  }
  const start = (): View => {
    const { boxes } = layout
    const names = [...boxes.values()].map(({ x, y, width }) => ({ x, y, width, height: HEAD }))
    return startView(layout, room, reading.least, boxes.get(reading.first ?? ''), names)
  }
  const isWhole = (): boolean => !ready() || isAllSeenAt(reading.least, layout, room)
  const asLeft = (): View | null => {
    const box = layout.boxes.get(last?.box ?? '')
    if (!last || !box) return null
    const { x, y, z } = last
    const at = { x: room.width / 2 + x - box.x * z, y: room.height / 2 + y - box.y * z, z }
    return heldView(at, layout, room)
  }
  const open = (way: Step['way']): Step | null => {
    if (!ready()) return null
    placed = true
    const part = shows === 'part' ? asLeft() : null
    last = undefined
    if (part) return step(part, way)
    if (shows === 'part') shows = 'start'
    return step(shows === 'all' ? fitView(layout, room) : start(), way)
  }
  const onward = (): 'all' | 'start' | null => {
    if (shows === 'part') return 'all'
    if (isWhole()) return null
    return shows === 'all' ? 'start' : 'all'
  }
  const anew = (): void => {
    placed = false
    kept = null
    wanted = null
    shown = null
    if (!entered) return
    last = entered
    ;({ shows, shown } = entered)
  }
  const move = (to: View, way: Step['way']): Step => {
    entered = undefined
    shows = 'part'
    wanted = null
    return step(heldView(to, layout, room), way)
  }
  const bring = (): Step | null => {
    if (!wanted || !placed || !ready()) return null
    const next = revealView(view, wanted, room)
    return next === view ? null : step(next, 'glide')
  }
  const fixed = ({ boxes }: Layout, follows: boolean): Placed | undefined => {
    const own = boxes.get(kept ?? picked?.box ?? '')
    if (own && (kept !== null || follows || isSeen(view, own, room))) return own
    return follows ? undefined : centred(view, [...boxes.values()], room)
  }

  return {
    view: () => view,
    room: () => room,
    limits: () => limitsOf(layout, room),
    next: onward,
    start: () => {
      const { z } = fitView(layout, room)
      return layout.boxes.has(reading.first ?? '') ? Math.max(reading.least, z) : z
    },
    enter: (size, left) => {
      placed = false
      room = size
      entered = left
      if (!left) return
      last = left
      ;({ shows, shown } = left)
    },
    left: () => {
      if (!placed) return last
      const near = centred(view, [...layout.boxes.values()], room)
      if (shows === 'start' || !near) return undefined
      const { x, y, z } = view
      const away = { x: x + near.x * z - room.width / 2, y: y + near.y * z - room.height / 2, z }
      return { ...away, shows, shown, box: near.id }
    },
    lay: (next, read = ANY) => {
      const before = layout
      const follows = shows === 'all' || (shows === 'start' && isWhole())
      const readsAnew = shows === 'start' && !picked && read.least !== reading.least
      const isAnew = placed && read.kind !== reading.kind && (shows !== 'part' || entered !== undefined)
      layout = next
      reading = read
      if (isAnew) anew()
      if (!placed) return open(isAnew ? 'cut' : 'now')
      if (before === next) return readsAnew ? open('now') : null
      const clicked = kept !== null
      const from = fixed(before, follows)
      const to = next.boxes.get(from?.id ?? '')
      kept = null
      if (clicked) {
        entered = undefined
        shows = 'part'
        wanted = null
      }
      if (from && to)
        return clicked || from.x !== to.x || from.y !== to.y
          ? step(heldView(stayView(view, from, to), next, room), 'cut')
          : null
      const grew = before.width !== next.width || before.height !== next.height
      return grew && follows ? open('glide') : null
    },
    keep: (box) => {
      kept = box
    },
    resize: (next) => {
      const changed = next.width !== room.width || next.height !== room.height
      const first = !placed
      const way = !first && leaving ? 'glide' : 'now'
      room = next
      leaving = false
      if (!first && !changed) return null
      const whole = first || !(shows === 'part' || picked) ? open(way) : null
      return bring() ?? whole
    },
    pick: (job, spot) => {
      if (job === null) {
        if (picked) {
          leaving = true
          wanted = null
        }
        picked = null
        shown = null
        return null
      }
      picked = { job, box: spot?.box }
      if (!spot) return null
      if (shown === job) {
        if (wanted) wanted = spot
        return null
      }
      shown = job
      wanted = spot
      return bring()
    },
    reveal: (part) => {
      wanted = part
      return bring()
    },
    halt: (at) => {
      view = at
    },
    pan: (dx, dy) => move({ x: view.x + dx, y: view.y + dy, z: view.z }, 'now'),
    zoom: (factor, at) =>
      move(
        zoomAt(view, at ?? { x: room.width / 2, y: room.height / 2 }, factor, limitsOf(layout, room)),
        at ? 'now' : 'glide',
      ),
    fit: () => {
      entered = undefined
      shows = isWhole() || shows === 'all' ? 'start' : 'all'
      return open('glide')
    },
  }
}
