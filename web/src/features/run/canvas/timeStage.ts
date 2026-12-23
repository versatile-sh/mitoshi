import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'
import { clamp } from '../../../lib/stats'
import { isModalOpen } from '../../../ui'
import { rowAt, rowOf, stretchOfJob, topsOf, usualRow, type Entry } from '../timeline'
import { listenHands, listenZoomKeys, type Spot } from './gestures'
import { createGlide } from './glide'
import { boxOfPiece, boxPath, hitIn, inkOf, type Hit, type PiecesOf, type Plot, type Scene } from './ink'
import { createLeftViews, pictureOf } from './leftViews'
import { createRooms } from './rooms'
import {
  fitSight,
  heldSight,
  limitsOf,
  nextZoom,
  pivotOf,
  pointAt,
  pxOf,
  rowPxOf,
  sightAt,
  sightOf,
  sightOfRow,
  slideSight,
  spotOf,
  startSight,
  ticksIn,
  viewOf,
  wordsAt,
  type Point,
  type Reach,
  type Sight,
  type Stretch,
  type Words,
  type Zoom,
} from './sight'
import { timedPieces, type Piece } from './strip'
import { createTimeInk, type TimeInk } from './timeInk'
import { linePast, type Word } from './words'
import {
  FIRST_ROWS,
  isWhole,
  markPaths,
  nextHeld,
  saidOf,
  wantedRows,
  type Held,
  type Said,
} from './heldRows'
import { createZooming, type Zooming } from './zooming'

type Box = { left: number; right: number; top: number; bottom: number }

/** What the pointer is on: a row, whether it is too low to say what it is, and the piece in it; `box` is where that is on the screen. */
export type Under = { entry: Entry; low: boolean; hit: Hit | null; box: Box }

/** The surface of a timeline: it owns what is in sight, in time and in the rows, and draws it outside React. */
export type TimeStage = {
  zooming: ExternalStore<Zooming>
  /** The rows of a large run that have to be elements now. */
  held: ExternalStore<Held>
  /** Tells the elements of the rows how much they say. */
  dress: () => void
  attach: (host: HTMLElement | null) => (() => void) | undefined
  draw: (scene: Scene) => void
  zoom: (direction: 1 | -1) => void
  fit: () => void
  bring: (at: Stretch) => void
  under: (at: { clientX: number; clientY: number }) => Under | null
  /** Which piece gets a line around it while the menu of its row is open. */
  point: (at: Under | null) => void
}

type Parts = {
  host: HTMLElement
  ruler: HTMLElement
  plot: HTMLElement
  names: HTMLElement
  thumb: HTMLElement | null
  ink: TimeInk
  scroller: Element
}

/** What a timeline measured; `pane` says that it scrolls its rows itself and the page does not. */
type Room = {
  pane: boolean
  width: number
  height: number
  first: number
  stuck: number
  least: number
  stacked: boolean
}

const NO_ROOM: Room = { pane: true, width: 0, height: 0, first: 0, stuck: 0, least: 30, stacked: false }

const rooms = createRooms<Room>()

const alike = (a: Room, b: Room): boolean =>
  a.pane === b.pane &&
  a.width === b.width &&
  a.height === b.height &&
  a.first === b.first &&
  a.stuck === b.stuck &&
  a.least === b.least &&
  a.stacked === b.stacked

const NAME_ROOM: Record<Words, number> = { all: 26, line: 14, name: 12, mark: 0 }

const SAME_SPOT = 2

const LEAST_ROOM = 160

type PiecesAt = (job: number, px: number) => readonly Piece[]

const noPieces: PiecesAt = () => []

const scrollerOf = (host: HTMLElement): Element => {
  for (let el: HTMLElement | null = host; el; el = el.parentElement)
    if (/auto|scroll/.test(getComputedStyle(el).overflowY)) return el
  return document.scrollingElement ?? document.documentElement
}

const partsOf = (host: HTMLElement): Parts | null => {
  const ruler = host.querySelector<HTMLElement>('[data-ruler]')
  const plot = host.querySelector<HTMLElement>('[data-plot]')
  const names = host.querySelector<HTMLElement>('[data-names]')
  if (!ruler || !plot || !names) return null
  return {
    host,
    ruler,
    plot,
    names,
    thumb: host.querySelector<HTMLElement>('[data-sight]'),
    ink: createTimeInk(host),
    scroller: host,
  }
}

const barsOver = (host: HTMLElement): number => {
  const bars = host.closest('.page')?.querySelectorAll<HTMLElement>('.page-bars, .page-bars > .section-tabs')
  return [...(bars ?? [])].find((el) => el.offsetHeight > 0)?.offsetHeight ?? 0
}

type Mode = 'start' | 'fit' | 'free'

type Left = { sight: Sight; mode: Mode; picked: number | null }

const leftViews = createLeftViews<Left>()

const modeOf = ({ zoom, squeeze }: Zoom): Mode => (zoom !== 1 ? 'free' : squeeze === 1 ? 'start' : 'fit')

const between = (from: number, to: number, e: number): number => from * (to / from) ** e

const piecesFrom = (scene: Scene): PiecesAt => {
  let at = 0
  let known = new Map<number, readonly Piece[]>()
  return (job, px) => {
    if (px !== at) {
      at = px
      known = new Map()
    }
    const strip = scene.strips.get(job)
    const made = known.get(job) ?? (strip ? timedPieces(strip, px) : [])
    known.set(job, made)
    return made
  }
}

export const createTimeStage = (): TimeStage => {
  const { zooming, tell } = createZooming()
  const held = createExternalStore(FIRST_ROWS)
  const glide = createGlide()
  let parts: Parts | null = null
  let scene: Scene | null = null
  let piecesAt = noPieces
  let reach: Reach = { span: 0, width: 0, rows: 0, row: 40, height: 0, first: 0 }
  let sight: Sight = { zoom: 1, squeeze: 1, from: 0, top: 0 }
  let mode: Mode = 'start'
  let tops: readonly number[] = [0]
  let said: readonly Said[] = []
  let room = NO_ROOM
  let checked = false
  let late = false
  let brought: number | null = null
  let back: number | null = null
  let kept: { point: Point; spot: Spot; sight: Sight } | null = null
  let goal: Sight | null = null
  let waiting = 0
  let filling = 0
  let near: number | null = null
  let drawn = { top: 0, bottom: 0 }
  let known = 0
  let pointed: { row: string; job: number; key: number } | null = null
  let words: readonly Word[] = []

  const ready = (): boolean => scene !== null && reach.span > 0 && reach.width > 0 && reach.height > 0

  const edge = ({ ruler, scroller }: Parts, stuck: number): number =>
    Math.max(0, scroller.getBoundingClientRect().top) + stuck + ruler.offsetHeight
  const topNow = (at: Parts, stuck = room.stuck): number =>
    at.scroller === at.host ? at.host.scrollTop : edge(at, stuck) - at.names.getBoundingClientRect().top
  const take = (next: Room): void => {
    room = next
    reach = { ...reach, width: next.width, height: next.height, first: next.first }
    parts?.host.style.setProperty('--tl-stick', `${next.stuck}px`)
  }
  const measure = (at: Parts): void => {
    const { host, ruler, plot, names } = at
    const scroller = scrollerOf(host)
    at.scroller = scroller
    const pane = scroller === host
    const foot = pane ? 0 : (host.parentElement?.querySelector<HTMLElement>('[data-foot]')?.offsetHeight ?? 0)
    const stuck = pane ? 0 : barsOver(host)
    const least = Number.parseFloat(getComputedStyle(names).gridAutoRows) || room.least
    const stacked = plot.offsetLeft === names.offsetLeft
    const width = plot.clientWidth
    known = topNow(at, stuck)
    const first = pane ? 0 : Math.min(0, known - scroller.scrollTop)
    const height = Math.max(LEAST_ROOM, scroller.clientHeight - stuck - ruler.offsetHeight - foot + first)
    take({ pane, width, height, first, stuck, least, stacked })
    if (width > 0) rooms.keep(host, room)
  }

  const plotNow = (): Plot => {
    const row = rowPxOf(sight, reach)
    return {
      px: pxOf(sight, reach),
      from: sight.from,
      width: reach.width,
      row,
      above: room.stacked ? NAME_ROOM[wordsAt(row, true)] : 0,
      dot: 1 / (devicePixelRatio || 1),
    }
  }
  const standing = (): Zooming => {
    const { zoom, squeeze } = goal ?? sight
    const ends = limitsOf(reach, squeeze)
    const start = zoom === 1 && squeeze === 1
    return {
      percent: Math.round(sight.zoom * 100),
      start: 100,
      out: zoom > ends.least * 1.001,
      in: zoom < ends.most * 0.999,
      next: zoom === 1 && squeeze < 1 ? 'start' : start && fitSight(reach).squeeze === 1 ? null : 'all',
    }
  }
  const dress = (): void => {
    for (const el of parts?.names.children ?? []) {
      const own = said[Number(el.getAttribute('data-at'))]
      if (!own) continue
      if (el.getAttribute('data-say') !== own.words) el.setAttribute('data-say', own.words)
      el.toggleAttribute('data-two', own.two)
    }
  }
  const drawnRows = (row: number): { first: number; last: number } => ({
    first: rowAt(tops, drawn.top / row),
    last: rowAt(tops, drawn.bottom / row) + 1,
  })
  const marks = (plot: Plot): void => {
    if (!parts || !scene) return
    const has = isWhole(scene.entries.length) ? null : new Set(held.get())
    const rows = { ...drawnRows(plot.row), isHeld: (i: number) => !has || has.has(i) }
    parts.ink.marks(markPaths(scene.entries, tops, said, rows, plot, room.stacked))
  }
  const hold = (): boolean => {
    cancelAnimationFrame(filling)
    if (!scene || !ready() || isWhole(scene.entries.length)) return false
    const row = rowPxOf(sight, reach)
    const at = (y: number): number => rowAt(tops, (sight.top + y) / row)
    const wanted = wantedRows(
      said,
      { first: at(0), last: at(viewOf(reach)) },
      near === null ? null : at(near),
    )
    const next = nextHeld(held.get(), wanted)
    if (next.length < wanted.length) filling = requestAnimationFrame(fill)
    if (next === held.get()) return false
    held.set(next)
    return true
  }
  const fill = (): void => {
    if (hold()) marks(plotNow())
  }
  const ticks = (plot: Plot): void => {
    if (!parts || !scene) return
    const at = (second: number): number => Math.round((second - plot.from) * plot.px)
    const seen = ticksIn(plot.from, Math.min(scene.span, plot.from + plot.width / plot.px), plot.px)
    const height = Math.max(reach.rows * plot.row, viewOf(reach))
    const from = Math.max(0, drawn.top)
    const to = Math.max(from, Math.min(height, drawn.bottom))
    parts.ink.ticks(seen, at, at(scene.span))
    const rules = seen.flatMap((t) =>
      linePast(at(t), { from, to }, words).map((p) => boxPath(at(t), p.from, 1, p.to - p.from)),
    )
    parts.ink.path('rule', rules.join(''))
    const now = scene.now === null ? null : at(scene.now) + 0.5
    const line = now === null ? [] : linePast(now, { from, to }, words)
    parts.ink.path('now', line.map((p) => `M${now} ${p.from}V${p.to}`).join(''))
  }
  const around = (plot: Plot): void => {
    if (!parts || !scene) return
    const i = pointed ? scene.entries.findIndex((e) => e.key === pointed?.row) : -1
    parts.ink.around(
      pointed && i >= 0 ? boxOfPiece(scene, tops, i, pointed, plot, (job) => piecesAt(job, plot.px)) : null,
    )
  }
  const paint = (): void => {
    if (!parts || !scene) return
    const plot = plotNow()
    const view = viewOf(reach)
    drawn = { top: sight.top - view, bottom: sight.top + view * 2 }
    const ink = inkOf(scene, tops, drawnRows(plot.row), plot, (job) => piecesAt(job, plot.px))
    words = ink.words
    parts.ink.paths(ink.paths)
    parts.ink.words(words)
    marks(plot)
    if (pointed) around(plot)
    ticks(plot)
  }
  const scroll = (at: Parts): void => {
    if ((!checked && !room.pane) || Math.abs(sight.top - known) < 0.5) return
    at.scroller.scrollTop += sight.top - topNow(at)
    known = topNow(at)
    if (known === sight.top) return
    const next = { ...sight, top: known }
    if (kept?.sight === sight) kept.sight = next
    sight = next
  }
  const show = (): void => {
    cancelAnimationFrame(waiting)
    waiting = 0
    if (!parts || !scene || !ready()) return
    const { host, names, thumb } = parts
    const row = rowPxOf(sight, reach)
    names.style.blockSize = `${reach.rows * row}px`
    said = saidOf(scene.entries, tops, row, room.stacked)
    hold()
    dress()
    scroll(parts)
    paint()
    const px = pxOf(sight, reach)
    const start = clamp(sight.from / reach.span, 0, 1)
    const share = clamp((sight.from + reach.width / px) / reach.span, 0, 1) - start
    thumb?.style.setProperty('transform', `translateX(${start * 100}%) scaleX(${share})`)
    host.toggleAttribute('data-zoomed', sight.zoom > 1.001)
    tell(standing())
  }
  const soon = (): void => {
    waiting ||= requestAnimationFrame(show)
  }
  const stop = (): void => {
    glide.stop()
    goal = null
  }
  const go = (to: Sight): void => {
    stop()
    mode = modeOf(to)
    if (!ready()) {
      sight = to
      return
    }
    const middle = { x: reach.width / 2, y: viewOf(reach) / 2 }
    const point = pointAt(sight, middle, reach)
    const last = spotOf(to, point, reach)
    const { zoom, squeeze } = sight
    goal = to
    glide.run((e) => {
      const spot = { x: middle.x + (last.x - middle.x) * e, y: middle.y + (last.y - middle.y) * e }
      const far = { zoom: between(zoom, to.zoom, e), squeeze: between(squeeze, to.squeeze, e) }
      sight = e === 1 ? to : sightAt(point, spot, far, reach)
      if (e === 1) goal = null
      show()
    })
  }

  const place = (again = true): void => {
    stop()
    if (!ready()) return
    if (mode === 'start') sight = heldSight({ ...startSight(reach), top: back ?? known }, reach)
    else sight = mode === 'fit' && again ? fitSight(reach) : heldSight(sight, reach)
    if (checked || room.pane) back = null
    show()
  }
  const worth = (): void => {
    if (!scene || !parts) return
    const row = usualRow(reach.height, scene.atFirst, room.least)
    tops = topsOf(scene.entries, row)
    reach = { ...reach, row, rows: tops.at(-1) ?? 0, span: scene.span }
    parts.names.style.gridTemplateRows = scene.entries
      .map((_, i) => `minmax(0,${((tops[i + 1] ?? 0) - (tops[i] ?? 0)).toFixed(4)}fr)`)
      .join(' ')
  }
  const follow = (): void => {
    if (Math.abs(known - sight.top) < 0.5) return
    sight = { ...sight, top: known }
    fill()
    const view = viewOf(reach)
    if (known < drawn.top + view / 2 || known + view * 1.5 > drawn.bottom) soon()
  }
  const scrolled = (): void => {
    if (!parts || !checked || !ready() || waiting || goal) return
    known = topNow(parts)
    follow()
  }

  const turn = (zoom: number, spot: Spot): void => {
    stop()
    const same = kept?.sight === sight && Math.hypot(kept.spot.x - spot.x, kept.spot.y - spot.y) <= SAME_SPOT
    const point = same && kept ? kept.point : pointAt(sight, spot, reach)
    sight = sightAt(point, spot, { ...sight, zoom }, reach)
    mode = modeOf(sight)
    kept = { point, spot, sight }
    soon()
  }
  const pickedRow = (): number => {
    const key = scene ? rowOf(scene.entries, scene.picked) : null
    return key === null || !scene ? -1 : scene.entries.findIndex((e) => e.key === key)
  }
  const bringPicked = (): void => {
    const index = ready() ? pickedRow() : -1
    if (index < 0) return
    sight = sightOfRow(sight, tops[index] ?? 0, tops[index + 1] ?? 0, reach)
    show()
  }
  const measured = (): void => {
    if (!parts) return
    const before = room
    measure(parts)
    checked = true
    if (!alike(before, room)) {
      worth()
      place()
    } else if (back !== null) place()
    else if (ready() && !waiting && !goal) follow()
    if (late) bringPicked()
    late = false
  }
  const pickedAt = (): (Stretch & { row: number }) | null => {
    const index = pickedRow()
    const entry = scene?.entries[index]
    if (!entry || entry.type === 'step') return null
    const row = entry.type === 'job' ? entry.row : entry.rows.find((r) => r.job.id === scene?.picked)
    const stretch = stretchOfJob(row)
    return stretch && { ...stretch, row: ((tops[index] ?? 0) + (tops[index + 1] ?? 0)) / 2 }
  }
  const starts = (): Point[] =>
    (scene?.entries ?? []).flatMap((e, i) => {
      const row = ((tops[i] ?? 0) + (tops[i + 1] ?? 0)) / 2
      const jobs = e.type === 'job' ? [e.row] : e.type === 'group' && !e.open ? e.rows : []
      return jobs.flatMap((r) => r.steps.map((s) => ({ at: s.from, row })))
    })
  const press = (direction: 1 | -1): void => {
    if (!ready()) return
    const from = goal ?? sight
    const row = rowPxOf(from, reach)
    const seen = {
      from: from.from,
      to: from.from + reach.width / pxOf(from, reach),
      top: from.top / row,
      bottom: (from.top + viewOf(reach)) / row,
    }
    const same = kept?.sight === from ? kept : null
    const point = same?.point ?? pivotOf(seen, pickedAt(), starts())
    const spot = same?.spot ?? spotOf(from, point, reach)
    const to = sightAt(point, spot, { ...from, zoom: nextZoom(from.zoom, direction) }, reach)
    kept = { point, spot, sight: to }
    go(to)
  }
  const fit = (): void => {
    if (!parts || !ready()) return
    measure(parts)
    worth()
    go(mode === 'fit' ? startSight(reach) : fitSight(reach))
  }
  const nearBy = (e: PointerEvent): void => {
    if (!parts || !scene || isWhole(scene.entries.length)) return
    near = e.clientY - parts.names.getBoundingClientRect().top - topNow(parts)
    fill()
  }
  const asLeft = (): Left => ({ sight: goal ?? sight, mode, picked: brought })
  const spotIn = (at: Spot): Spot | null => {
    if (!parts) return null
    const host = parts.host.getBoundingClientRect()
    return {
      x: clamp(at.x + host.left - parts.plot.getBoundingClientRect().left, 0, reach.width),
      y: at.y + host.top - edge(parts, room.stuck),
    }
  }

  return {
    zooming,
    held,
    dress,
    attach: (el) => {
      if (!el) return undefined
      parts = partsOf(el)
      checked = false
      const before = rooms.recall(el)
      if (before) {
        take(before)
        known = before.first
      }
      const run = pictureOf(el)
      const last = leftViews.recall(run)
      if (last) {
        ;({ sight, mode } = last)
        brought = last.picked
        back = sight.top
      }
      const stopViews = leftViews.watch(run, asLeft)
      const observer = new ResizeObserver(measured)
      for (const part of [el, parts?.plot, document.documentElement]) if (part) observer.observe(part)
      const stopHands = listenHands(el, {
        pan: (dx, dy) => {
          if (!ready()) return
          stop()
          sight = slideSight(sight, dx, dy, reach)
          soon()
        },
        zoom: (factor, at) => {
          const spot = spotIn(at)
          if (ready() && spot) turn(sight.zoom * factor, spot)
        },
        scroll: (dx, dy) => {
          if (sight.zoom <= 1 || Math.abs(dx) <= Math.abs(dy)) return false
          stop()
          sight = slideSight(sight, -dx, 0, reach)
          soon()
          return true
        },
        moving: () => undefined,
      })
      const stopKeys = listenZoomKeys({ zoom: press, fit, blocked: isModalOpen })
      document.addEventListener('scroll', scrolled, { capture: true, passive: true })
      el.addEventListener('pointermove', nearBy, { passive: true })
      return () => {
        stop()
        cancelAnimationFrame(waiting)
        cancelAnimationFrame(filling)
        waiting = 0
        observer.disconnect()
        stopViews()
        stopHands()
        stopKeys()
        document.removeEventListener('scroll', scrolled, { capture: true })
        el.removeEventListener('pointermove', nearBy)
        parts = null
      }
    },
    draw: (next) => {
      const grew = scene !== null && scene.atFirst.join() !== next.atFirst.join()
      const picked = next.picked !== null && next.picked !== brought
      brought = next.picked
      scene = next
      piecesAt = piecesFrom(next)
      worth()
      if (goal) show()
      else place(grew)
      if (picked && checked) bringPicked()
      else late ||= picked
    },
    zoom: press,
    fit,
    bring: (at) => {
      if (!ready() || sight.zoom <= 1) return
      const to = sightOf(goal ?? sight, at, reach)
      if (to !== (goal ?? sight)) go(to)
    },
    under: ({ clientX, clientY }) => {
      if (!parts || !scene || !ready()) return null
      const plot = plotNow()
      const rows = parts.names.getBoundingClientRect()
      const { left } = parts.plot.getBoundingClientRect()
      const y = (clientY - rows.top) / plot.row
      const index = rowAt(tops, y)
      const entry = scene.entries[index]
      if (!entry || y < 0 || y > reach.rows) return null
      const low = ['name', 'mark', 'block'].includes(said[index]?.words ?? '')
      const at = { x: clientX - left, y: clientY - rows.top }
      const piecesOf: PiecesOf = (job) => piecesAt(job, plot.px)
      const hit = at.x < 0 ? null : hitIn(scene, tops, index, at, plot, piecesOf, words)
      const box = {
        left: low || !hit ? clientX - 1 : left + Math.max(0, hit.x),
        right: low || !hit ? clientX + 1 : left + Math.min(plot.width, hit.x + hit.width),
        top: rows.top + (tops[index] ?? 0) * plot.row,
        bottom: rows.top + (tops[index + 1] ?? 0) * plot.row,
      }
      return { entry, low, hit, box }
    },
    point: (at) => {
      const hit = at?.hit
      pointed = at && hit?.on === 'piece' ? { row: at.entry.key, job: hit.job.id, key: hit.piece.key } : null
      if (ready()) around(plotNow())
    },
  }
}
