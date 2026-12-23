import {
  asSeen,
  figuresIn,
  heightened,
  isFolded,
  isSplit,
  lined,
  snapped,
  type Dir,
  type Drop,
  type Node,
  type Pane,
  type Side,
  type Split,
} from './board'
import { clamp, sum } from './stats'

export type Room = { w: number; h: number }

/** A place on the board in whole pixels. */
export type Box = Room & { x: number; y: number }

/** What a pane is to the layout: how narrow it may get, how low it may get at a width, and whether it is a figure. */
export type Kinds = {
  narrowest: (p: Pane) => number
  lowest: (p: Pane, width: number) => number
  isFigure: (p: Pane) => boolean
}

/** What a layout keeps to: the kinds of its panes, the gap between two of them and the thickness of a folded one. */
export type Measures = Kinds & { gap: number; bar: number }

/** The line after a part of a split, between the two open parts that change when it is pulled. */
export type Seam = { id: string; dir: Dir; path: readonly number[]; between: readonly [number, number] }

/** A line where it stands. It may be pulled from `low` to `high`; at `base` the part before it would have no room, and both parts together have `both`. `figures` are the parts of its split that have a height by themselves. */
export type Line = Seam & {
  box: Box
  at: number
  base: number
  both: number
  low: number
  high: number
  from: number
  length: number
  seen: readonly number[]
  figures: readonly number[]
}

export type Laid = { boxes: ReadonlyMap<string, Box>; lines: readonly Line[] }

/** Where something of this size begins to stay inside the room, as near as it can to where it wants to begin. */
export const heldIn = (start: number, size: number, room: number): number =>
  clamp(start, 0, Math.max(0, room - size))

const gapsIn = (s: Split, m: Measures): number => m.gap * (s.parts.length - 1)

const narrowestOf = (n: Node, m: Measures): number => {
  if (!isSplit(n)) return isFolded(n) ? m.bar : m.narrowest(n)
  const parts = n.parts.map((p) => narrowestOf(p, m))
  return n.dir === 'row' ? sum(parts) + gapsIn(n, m) : Math.max(...parts)
}

type Want = { share: number; floor: number }

/** Shares room out by size, but never less than the floor of a part; floors that do not fit together shrink alike. */
const sharedOut = (total: number, wants: readonly Want[]): number[] => {
  const least = sum(wants.map((w) => w.floor))
  if (least >= total) return wants.map((w) => (least > 0 ? (total * w.floor) / least : 0))
  const held = new Set<Want>()
  for (;;) {
    const open = wants.filter((w) => !held.has(w))
    const room = total - sum([...held].map((w) => w.floor))
    const shares = sum(open.map((w) => w.share))
    const sizeOf = (w: Want): number => (shares > 0 ? (room * w.share) / shares : room / open.length)
    const short = open.filter((w) => sizeOf(w) < w.floor)
    if (short.length === 0) return wants.map((w) => (held.has(w) ? w.floor : sizeOf(w)))
    for (const w of short) held.add(w)
  }
}

const inWholePixels = (sizes: readonly number[]): number[] => {
  let exact = 0
  let done = 0
  return sizes.map((s) => {
    exact += s
    const size = Math.round(exact) - done
    done += size
    return size
  })
}

type Sizes = { seen: number[]; floors: number[]; figures: number[] }

const lowestOf = (n: Node, width: number, m: Measures): number => {
  if (!isSplit(n)) return isFolded(n) ? m.bar : m.lowest(n, width)
  if (n.dir === 'column') return sum(n.parts.map((p) => lowestOf(p, width, m))) + gapsIn(n, m)
  const { seen } = sizesIn(n, { w: width, h: 0 }, m)
  return Math.max(...n.parts.map((p, i) => lowestOf(p, seen[i] ?? 0, m)))
}

const sizesIn = (s: Split, room: Room, m: Measures): Sizes => {
  const row = s.dir === 'row'
  const total = Math.max(0, (row ? room.w : room.h) - gapsIn(s, m))
  const closed = isFolded(s)
  const thick = Math.min(m.bar, total / s.parts.length)
  const isBar = (p: Node): boolean => !closed && isFolded(p)
  const figures = closed ? [] : figuresIn(s, m.isFigure)
  const isLeast = (p: Node, i: number): boolean => isBar(p) || (figures.includes(i) && !p.tall)
  const floors = s.parts.map((p) => (isBar(p) ? 0 : row ? narrowestOf(p, m) : lowestOf(p, room.w, m)))
  const open = sharedOut(
    total - thick * s.parts.filter(isBar).length,
    s.parts.map((p, i) => ({ share: isLeast(p, i) ? 0 : p.size, floor: floors[i] ?? 0 })),
  )
  return { seen: inWholePixels(s.parts.map((p, i) => (isBar(p) ? thick : (open[i] ?? 0)))), floors, figures }
}

const openFrom = (parts: readonly Node[], from: number, step: 1 | -1): number => {
  for (let i = from; ; i += step) {
    const p = parts[i]
    if (!p) return -1
    if (!isFolded(p)) return i
  }
}

const seamAt = (s: Split, i: number, path: readonly number[]): Seam | null => {
  const a = openFrom(s.parts, i, -1)
  const b = openFrom(s.parts, i + 1, 1)
  return a < 0 || b < 0 || i >= s.parts.length - 1
    ? null
    : { id: `${path.join('.')}/${i}`, dir: s.dir, path, between: [a, b] }
}

/** The lines of a board that can be pulled, wherever they stand. */
export const seamsOf = (n: Node, path: readonly number[] = []): Seam[] => {
  if (!isSplit(n)) return []
  return n.parts.flatMap((p, i) => {
    const seam = seamAt(n, i, path)
    const inner = seamsOf(p, [...path, i])
    return seam ? [seam, ...inner] : inner
  })
}

/** Where every pane of a board stands in a room and where the lines are that can be pulled. The panes fill the room exactly; figures alone in a column are as high as they need, and when the room is too small for all, all give in alike. */
export const laidOut = (root: Node, room: Room, m: Measures): Laid => {
  const boxes = new Map<string, Box>()
  const lines: Line[] = []
  const lay = (n: Node, box: Box, path: readonly number[]): void => {
    if (!isSplit(n)) {
      boxes.set(n.id, box)
      return
    }
    const row = n.dir === 'row'
    const from = row ? box.x : box.y
    const length = row ? box.w : box.h
    const { seen, floors, figures } = sizesIn(n, box, m)
    const starts = seen.map((_, i) => from + sum(seen.slice(0, i)) + m.gap * i)
    n.parts.forEach((p, i) => {
      const start = starts[i] ?? from
      const size = seen[i] ?? 0
      lay(p, row ? { ...box, x: start, w: size } : { ...box, y: start, h: size }, [...path, i])
      const seam = seamAt(n, i, path)
      if (!seam) return
      const [a, b] = seam.between
      const end = start + size
      const before = seen[a] ?? 0
      const after = seen[b] ?? 0
      const at = end + m.gap / 2
      const base = at - before
      lines.push({
        ...seam,
        box: row ? { ...box, x: end, w: m.gap } : { ...box, y: end, h: m.gap },
        at,
        base,
        both: before + after,
        low: base + Math.min(before, floors[a] ?? 0),
        high: base + before + after - Math.min(after, floors[b] ?? 0),
        from,
        length,
        seen,
        figures,
      })
    })
  }
  lay(root, { x: 0, y: 0, w: Math.floor(room.w), h: Math.floor(room.h) }, [])
  return { boxes, lines }
}

const FRACTIONS = [1 / 4, 1 / 3, 1 / 2, 2 / 3, 3 / 4]

const needsOf = ({ between: [a, b], figures, low, high }: Line): number[] => [
  ...(figures.includes(a) ? [low] : []),
  ...(figures.includes(b) ? [high] : []),
]

/** Where a pulled line comes to rest: near a quarter, a third or the half of its split, in line with another one, or at the height that figures need, it snaps there. */
export const restOf = (line: Line, lines: readonly Line[], to: number, within: number): number => {
  const others = lines.filter((l) => l.dir === line.dir && l.id !== line.id).map((l) => l.at)
  const places = [...FRACTIONS.map((f) => line.from + line.length * f), ...others, ...needsOf(line)]
  return snapped(
    clamp(to, line.low, line.high),
    places.filter((p) => p >= line.low && p <= line.high),
    within,
  )
}

const NOTICED = 0.5

/** The board after one of its lines was pulled to a place. Figures beside it have the height they were given then, until the line is back where they have no more than they need. */
export const pulled = (root: Node, line: Line, to: number): Node => {
  const { path, between, figures, base, both, low, high } = line
  const at = clamp(to, low, high)
  const next = lined(asSeen(root, path, line.seen), path, between, both > 0 ? (at - base) / both : 0.5)
  const isTall = new Map([
    [between[0], at - low > NOTICED],
    [between[1], high - at > NOTICED],
  ])
  return heightened(next, path, new Map([...isTall].filter(([i]) => figures.includes(i))))
}

/** The board after a double click on a line: figures get the height they need, and any other two parts the same size. */
export const evenedAt = (root: Node, line: Line): Node => {
  const [need, ...more] = needsOf(line)
  return pulled(root, line, need !== undefined && more.length === 0 ? need : line.base + line.both / 2)
}

export type Point = { x: number; y: number }

/** The lines within `reach` of a point: one, or all that meet there. */
export const linesAt = (lines: readonly Line[], { x, y }: Point, reach: number): Line[] =>
  lines.filter(
    ({ box }) =>
      x >= box.x - reach && x <= box.x + box.w + reach && y >= box.y - reach && y <= box.y + box.h + reach,
  )

const sideOf = (box: Box, { x, y }: Point): Side => {
  const across = box.w > 0 ? (x - box.x) / box.w - 0.5 : 0
  const down = box.h > 0 ? (y - box.y) / box.h - 0.5 : 0
  if (Math.abs(across) > Math.abs(down)) return across < 0 ? 'left' : 'right'
  return down < 0 ? 'top' : 'bottom'
}

const isIn = (box: Box, { x, y }: Point, gap: number): boolean =>
  x >= box.x && x <= box.x + box.w + gap && y >= box.y && y <= box.y + box.h + gap

/** Where a pane that is held at a point would land: along the edge of the board when that is nearer than `rim`, else at the nearest side of the pane below it. */
export const dropAt = (laid: Laid, room: Room, point: Point, rim: number): Drop | null => {
  const { x, y } = point
  const edges: [Side, number][] = [
    ['left', x],
    ['right', room.w - x],
    ['top', y],
    ['bottom', room.h - y],
  ]
  const edge = edges.toSorted((a, b) => a[1] - b[1])[0]
  if (laid.boxes.size > 1 && edge && edge[1] < rim) return { side: edge[0], on: null }
  for (const [id, box] of laid.boxes) if (isIn(box, point, 1)) return { side: sideOf(box, point), on: id }
  return null
}

const partOf = (box: Box, side: Side, share: number): Box => {
  const w = side === 'left' || side === 'right' ? Math.round(box.w * share) : box.w
  const h = side === 'top' || side === 'bottom' ? Math.round(box.h * share) : box.h
  return {
    x: side === 'right' ? box.x + box.w - w : box.x,
    y: side === 'bottom' ? box.y + box.h - h : box.y,
    w,
    h,
  }
}

/** The place that a drop would take, to mark it on the board: half of the pane it lands on, or a band along the edge, and never higher than `high`, what the pane will have there. */
export const markOf = (laid: Laid, room: Room, drop: Drop, high = room.h): Box | null => {
  const box = drop.on === null ? { x: 0, y: 0, ...room } : laid.boxes.get(drop.on)
  if (!box) return null
  const mark = partOf(box, drop.side, drop.on === null ? (drop.share ?? 1 / 3) : 1 / 2)
  const h = drop.side === 'top' || drop.side === 'bottom' ? Math.min(mark.h, high) : mark.h
  return { ...mark, h, y: drop.side === 'bottom' ? box.y + box.h - h : mark.y }
}
