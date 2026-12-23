import { isRecord } from './record'

export type Dir = 'row' | 'column'
export type Side = 'left' | 'right' | 'top' | 'bottom'

/** One panel on a board; `size` is its share of the split it stands in, and a `folded` one shows no more than its name. */
export type Pane = { id: string; panel: string; repo?: string; folded?: true; size: number }

/** Parts beside each other (`row`) or one above the other (`column`); their sizes add up to one. */
export type Split = { dir: Dir; size: number; parts: Node[] }

export type Node = Pane | Split

/** A place on the board in shares of its width and height. */
export type Rect = { x: number; y: number; w: number; h: number }

export const MAX_PANES = 24
export const MAX_DEPTH = 6
const ID = /^[a-z0-9][a-z0-9_-]{0,47}$/
const PANEL = /^[a-z][a-z0-9-]{0,40}(:[a-z0-9][a-z0-9_-]{0,63})?$/
const REPO = /^[A-Za-z0-9_.-]{1,100}\/[A-Za-z0-9_.-]{1,100}$/

export const isSplit = (n: Node): n is Split => 'parts' in n

/** The panes of a board as a reader meets them. */
export const panesOf = (n: Node | null): Pane[] =>
  n === null ? [] : isSplit(n) ? n.parts.flatMap(panesOf) : [n]

export const paneOf = (n: Node | null, id: string): Pane | undefined => panesOf(n).find((p) => p.id === id)

/** True when every pane of a part is folded, so the part needs no more room than a name. */
export const isFolded = (n: Node): boolean => (isSplit(n) ? n.parts.every(isFolded) : n.folded === true)

const depthOf = (n: Node): number => (isSplit(n) ? 1 + Math.max(0, ...n.parts.map(depthOf)) : 0)

/** Whether a board may be kept: not too many panes, and not too many splits inside each other. */
export const isWithin = (n: Node): boolean => depthOf(n) <= MAX_DEPTH && panesOf(n).length <= MAX_PANES

const sized = <T extends Node>(n: T, size: number): T => ({ ...n, size })

const shared = (parts: Node[]): Node[] => {
  const total = parts.reduce((sum, p) => sum + p.size, 0)
  return parts.map((p) => sized(p, total > 0 ? p.size / total : 1 / parts.length))
}

/** The same board without empty splits, splits of one part, or a split right inside one of its own direction. */
export const tidy = (n: Node | null): Node | null => {
  if (n === null || !isSplit(n)) return n
  const parts = n.parts.flatMap((p): Node[] => {
    const t = tidy(p)
    if (t === null) return []
    return isSplit(t) && t.dir === n.dir ? t.parts.map((c) => sized(c, c.size * t.size)) : [t]
  })
  const only = parts[0]
  if (only === undefined) return null
  if (parts.length > 1) return { ...n, parts: shared(parts) }
  return tidy(sized(only, n.size))
}

const mapPane = (n: Node, id: string, change: (p: Pane) => Node | null): Node | null => {
  if (!isSplit(n)) return n.id === id ? change(n) : n
  return { ...n, parts: n.parts.flatMap((p) => mapPane(p, id, change) ?? []) }
}

const opened = ({ folded: _folded, ...p }: Pane): Pane => p

const withOneOpen = (n: Node): Node => {
  const first = panesOf(n)[0]
  return first && isFolded(n) ? (mapPane(n, first.id, opened) ?? n) : n
}

const whole = (n: Node | null): Node | null => {
  const t = tidy(n)
  return t === null ? null : withOneOpen(sized(t, 1))
}

/** The board without one pane; the ones beside it take its room. */
export const without = (n: Node | null, id: string): Node | null =>
  n === null ? null : whole(mapPane(n, id, () => null))

const dirOf = (side: Side): Dir => (side === 'left' || side === 'right' ? 'row' : 'column')
const isBefore = (side: Side): boolean => side === 'left' || side === 'top'

const pair = (side: Side, at: Node, added: Node): Split => ({
  dir: dirOf(side),
  size: at.size,
  parts: isBefore(side) ? [added, at] : [at, added],
})

const placeOf = (parts: readonly Node[], id: string): number =>
  parts.findIndex((p) => !isSplit(p) && p.id === id)

const isEven = (s: Split): boolean => s.parts.every((p) => Math.abs(p.size - 1 / s.parts.length) < 0.01)

const joined = (n: Node, target: string, side: Side, pane: Pane): Node => {
  if (!isSplit(n)) return n.id === target ? pair(side, n, pane) : n
  const at = placeOf(n.parts, target)
  const there = n.parts[at]
  if (!there || n.dir !== dirOf(side))
    return { ...n, parts: n.parts.map((p) => joined(p, target, side, pane)) }
  const size = isEven(n) ? there.size : there.size / 2
  const parts = n.parts
    .with(at, sized(there, size))
    .toSpliced(isBefore(side) ? at : at + 1, 0, sized(pane, size))
  return { ...n, parts }
}

const rescaled = (n: Node): Node => (isSplit(n) ? { ...n, parts: shared(n.parts.map(rescaled)) } : n)

/** Puts a pane at one side of another; both share the room the other had, and parts that were all the same size stay so. */
export const beside = (n: Node | null, target: string, side: Side, pane: Pane): Node =>
  whole(n && rescaled(joined(n, target, side, sized(pane, 0)))) ?? sized(pane, 1)

/** Puts a pane along a whole edge of the board; `share` is how much of the board it takes. */
export const atEdge = (n: Node | null, side: Side, pane: Pane, share = 1 / 3): Node =>
  n === null
    ? sized(pane, 1)
    : (whole({ ...pair(side, sized(n, 1 - share), sized(pane, share)), size: 1 }) ?? sized(pane, 1))

export type Drop = { side: Side; on: string } | { side: Side; on: null; share?: number }

const reordered = (n: Node, id: string, target: string, side: Side): Node | null => {
  if (!isSplit(n)) return null
  const from = placeOf(n.parts, id)
  const pane = n.parts[from]
  if (pane && n.dir === dirOf(side) && placeOf(n.parts, target) >= 0) {
    const rest = n.parts.toSpliced(from, 1)
    const at = placeOf(rest, target) + (isBefore(side) ? 0 : 1)
    return { ...n, parts: rest.toSpliced(at, 0, pane) }
  }
  for (const [i, p] of n.parts.entries()) {
    const next = reordered(p, id, target, side)
    if (next) return { ...n, parts: n.parts.with(i, next) }
  }
  return null
}

/** Takes a pane from its place and puts it where it was dropped: beside one of its own row it keeps its size, and a drop on itself changes nothing. */
export const moved = (n: Node, id: string, drop: Drop): Node => {
  const pane = paneOf(n, id)
  if (pane === undefined || drop.on === id) return n
  if (drop.on !== null) {
    const row = reordered(n, id, drop.on, drop.side)
    if (row) return row
  }
  const rest = without(n, id)
  if (rest === null) return n
  return drop.on === null ? atEdge(rest, drop.side, pane, drop.share) : beside(rest, drop.on, drop.side, pane)
}

/** Two panes in each other's place, with the sizes of those places. */
export const swapped = (n: Node, a: string, b: string): Node => {
  const one = paneOf(n, a)
  const other = paneOf(n, b)
  if (!one || !other) return n
  const change = (m: Node): Node =>
    isSplit(m)
      ? { ...m, parts: m.parts.map(change) }
      : m.id === a
        ? sized(other, m.size)
        : m.id === b
          ? sized(one, m.size)
          : m
  return change(n)
}

/** The board with other facts of one pane, such as the repository it is about. */
export const changed = (n: Node, id: string, change: (p: Pane) => Pane): Node => mapPane(n, id, change) ?? n

/** Folds a pane to its name or opens it again; the last open one stays open. */
export const folded = (n: Node, id: string, fold: boolean): Node =>
  withOneOpen(changed(n, id, (p) => (fold ? { ...p, folded: true } : opened(p))))

const at = (n: Node, path: readonly number[], change: (s: Split) => Split): Node => {
  if (!isSplit(n)) return n
  const [first, ...rest] = path
  if (first === undefined) return change(n)
  return { ...n, parts: n.parts.map((p, i) => (i === first ? at(p, rest, change) : p)) }
}

/** Moves the line between two parts of the split at `path`: the first of the two then takes `share` of what both have. */
export const lined = (
  n: Node,
  path: readonly number[],
  [first, second]: readonly [number, number],
  share: number,
): Node =>
  at(n, path, (s) => {
    const a = s.parts[first]
    const b = s.parts[second]
    if (a === undefined || b === undefined) return s
    const both = a.size + b.size
    const size = both * Math.min(1, Math.max(0, share))
    return { ...s, parts: s.parts.with(first, sized(a, size)).with(second, sized(b, both - size)) }
  })

/** The parts of the split at `path` with the sizes they have on the screen, so a line that is pulled starts where it is seen; folded parts keep the size they open with. */
export const asSeen = (n: Node, path: readonly number[], seen: readonly number[]): Node =>
  at(n, path, (s) => {
    const open = s.parts.flatMap((p, i) => (isFolded(p) ? [] : [{ share: p.size, px: seen[i] ?? 0 }]))
    const all = open.reduce((total, o) => total + o.px, 0)
    const shares = open.reduce((total, o) => total + o.share, 0)
    if (all <= 0) return s
    return {
      ...s,
      parts: s.parts.map((p, i) => (isFolded(p) ? p : sized(p, (shares * (seen[i] ?? 0)) / all))),
    }
  })

const holds = (n: Node, id: string): boolean => (isSplit(n) ? n.parts.some((p) => holds(p, id)) : n.id === id)

/** One pane larger or smaller in both directions: `by` multiplies its part of every split around it. */
export const scaled = (n: Node, id: string, by: number): Node => {
  if (!isSplit(n)) return n
  return {
    ...n,
    parts: shared(n.parts.map((p) => (holds(p, id) ? sized(scaled(p, id, by), p.size * by) : p))),
  }
}

/** The line that makes a pane wider (`row`) or taller (`column`): the one after it, else the one before it. `after` says which. */
export const edgeOf = (
  n: Node,
  id: string,
  dir: Dir,
): { path: number[]; index: number; after: boolean } | null => {
  if (!isSplit(n)) return null
  const i = n.parts.findIndex((p) => holds(p, id))
  const part = n.parts[i]
  if (!part) return null
  const inner = edgeOf(part, id, dir)
  if (inner) return { ...inner, path: [i, ...inner.path] }
  if (n.dir !== dir) return null
  const after = i < n.parts.length - 1
  return { path: [], index: after ? i : i - 1, after }
}

/** Where every pane stands, in shares of the board. */
export const rectsOf = (n: Node | null, box: Rect = { x: 0, y: 0, w: 1, h: 1 }): Map<string, Rect> => {
  const out = new Map<string, Rect>()
  const walk = (m: Node, r: Rect): void => {
    if (!isSplit(m)) {
      out.set(m.id, r)
      return
    }
    let from = 0
    for (const p of m.parts) {
      walk(
        p,
        m.dir === 'row'
          ? { ...r, x: r.x + from * r.w, w: p.size * r.w }
          : { ...r, y: r.y + from * r.h, h: p.size * r.h },
      )
      from += p.size
    }
  }
  if (n !== null) walk(n, box)
  return out
}

const overlap = (a0: number, a1: number, b0: number, b1: number): number =>
  Math.min(a1, b1) - Math.max(a0, b0)

/** The pane that touches another at one side, the one with the longest common edge. */
export const neighbour = (n: Node, id: string, side: Side): string | undefined => {
  const rects = rectsOf(n)
  const own = rects.get(id)
  if (own === undefined) return undefined
  let best: string | undefined
  let most = 1e-6
  for (const [other, r] of rects) {
    const gap = {
      left: own.x - (r.x + r.w),
      right: r.x - (own.x + own.w),
      top: own.y - (r.y + r.h),
      bottom: r.y - (own.y + own.h),
    }[side]
    const common =
      dirOf(side) === 'row'
        ? overlap(own.y, own.y + own.h, r.y, r.y + r.h)
        : overlap(own.x, own.x + own.w, r.x, r.x + r.w)
    if (other !== id && Math.abs(gap) < 1e-6 && common > most) {
      best = other
      most = common
    }
  }
  return best
}

const every = (n: Node, test: (p: Pane) => boolean): boolean => panesOf(n).every(test)

const MOST_FIGURES = 6
const WIDE = 2.1
const FIGURES = 0.15

/** Puts a new pane where it fits by itself: a figure ends the row of figures, anything else takes half of the largest pane. */
export const placed = (n: Node | null, pane: Pane, isFigure: (p: Pane) => boolean): Node => {
  if (n === null) return sized(pane, 1)
  if (isFigure(pane)) {
    const rows = isSplit(n) && n.dir === 'column' ? n.parts : [n]
    const row = rows.find((r) => every(r, isFigure) && panesOf(r).length < MOST_FIGURES)
    const last = row && panesOf(row).at(-1)
    if (!row || !last) return atEdge(n, 'top', pane, FIGURES)
    const wide = beside(n, last.id, 'right', pane)
    return tidy(evened(wide, new Set([...panesOf(row).map((p) => p.id), pane.id]))) ?? wide
  }
  const rects = rectsOf(n)
  const area = (p: Pane): number => {
    const r = rects.get(p.id)
    return r ? r.w * r.h : 0
  }
  const largest = panesOf(n)
    .filter((p) => !isFigure(p) && !p.folded)
    .toSorted((a, b) => area(b) - area(a))[0]
  if (!largest) return atEdge(n, 'bottom', pane, 1 - FIGURES)
  const r = rects.get(largest.id)
  return beside(n, largest.id, r && r.w * WIDE >= r.h ? 'right' : 'bottom', pane)
}

const evened = (n: Node, ids: ReadonlySet<string>): Node => {
  if (!isSplit(n)) return n
  const all = n.parts.every((p) => !isSplit(p) && ids.has(p.id))
  return {
    ...n,
    parts: n.parts.map((p) => (all ? sized(p, 1 / n.parts.length) : evened(p, ids))),
  }
}

export type Share = { id: string; panel: string; repo?: string; span: number }

const COLUMNS = 12

/** A board out of panels with a width of 1 to 12 columns, row by row; a row that is not full is stretched to the edge. */
export const boardOf = (panels: readonly Share[], isFigure: (p: Pane) => boolean): Node | null => {
  const rows: Pane[][] = []
  let used = COLUMNS
  for (const { span, ...p } of panels) {
    if (used + span > COLUMNS) {
      rows.push([])
      used = 0
    }
    used += span
    rows.at(-1)?.push({ ...p, size: span })
  }
  const parts = rows.map((r): Node => ({
    dir: 'row',
    size: r.every(isFigure) ? FIGURES : 0.5,
    parts: r,
  }))
  return whole({ dir: 'column', size: 1, parts })
}

const readSize = (v: unknown): number | null =>
  typeof v === 'number' && Number.isFinite(v) && v > 0 && v <= 1 ? v : null

const readNode = (v: unknown, depth: number, seen: Set<string>): Node | null => {
  if (!isRecord(v) || depth > MAX_DEPTH) return null
  const size = readSize(v['size']) ?? 1
  const parts = v['parts']
  if (Array.isArray(parts)) {
    const dir = v['dir'] === 'row' ? 'row' : 'column'
    return { dir, size, parts: parts.flatMap((p) => readNode(p, depth + 1, seen) ?? []) }
  }
  const id = v['id']
  const panel = v['panel']
  const repo = v['repo']
  if (typeof id !== 'string' || !ID.test(id) || seen.has(id) || seen.size >= MAX_PANES) return null
  if (typeof panel !== 'string' || !PANEL.test(panel)) return null
  seen.add(id)
  return {
    id,
    panel,
    size,
    ...(typeof repo === 'string' && REPO.test(repo) ? { repo } : {}),
    ...(v['folded'] === true ? { folded: true } : {}),
  }
}

/** The board a stored or received value stands for; a part that cannot be read is left out, and nothing readable gives null. */
export const readBoard = (v: unknown): Node | null => whole(readNode(v, 0, new Set()))

const short = (size: number): number => Math.max(0.00001, Math.round(size * 100_000) / 100_000)

/** The board with sizes of five decimals, as it is stored: no line moves by a pixel. */
export const sizedShort = (n: Node): Node =>
  isSplit(n) ? { ...n, size: short(n.size), parts: n.parts.map(sizedShort) } : { ...n, size: short(n.size) }

const lookOf = (n: Node): string =>
  isSplit(n)
    ? `${n.dir} ${short(n.size)} (${n.parts.map(lookOf).join(' ')})`
    : `${n.panel} ${n.repo ?? ''} ${n.folded ? 'folded' : 'open'} ${short(n.size)}`

/** Whether two boards show the same panels in the same places. */
export const isAlike = (a: Node, b: Node): boolean => a === b || lookOf(a) === lookOf(b)

/** The first free id for a pane of this panel. */
export const freeId = (n: Node | null, panel: string): string => {
  const taken = new Set(panesOf(n).map((p) => p.id))
  const name = panel.replace(':', '-').slice(0, 40)
  let i = 1
  while (taken.has(`${name}-${i}`)) i += 1
  return `${name}-${i}`
}

/** The nearest of the places a line may snap to, or the place itself when none is near. */
export const snapped = (value: number, places: readonly number[], within: number): number => {
  let best = value
  let least = within
  for (const p of places) {
    const d = Math.abs(p - value)
    if (d <= least) {
      best = p
      least = d
    }
  }
  return best
}
